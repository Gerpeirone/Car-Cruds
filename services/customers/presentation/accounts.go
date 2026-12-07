package presentation

import (
	"crypto/sha256"
	"errors"
	"mime"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/Gerpeirone/Car-Cruds/internal/platform"
	"github.com/Gerpeirone/Car-Cruds/services/customers/business"
)

type rateWindow struct {
	until time.Time
	count int
}

type AccountHandler struct {
	signer     *platform.AccessSigner
	service    business.Accounts
	hashSlots  chan struct{}
	mu         sync.Mutex
	global     rateWindow
	accounts   map[[32]byte]rateWindow
	pruneAfter time.Time
}

func NewAccountHandler(service business.Accounts, signer *platform.AccessSigner) *AccountHandler {
	return &AccountHandler{signer: signer, service: service, hashSlots: make(chan struct{}, 2), accounts: make(map[[32]byte]rateWindow)}
}

func (h *AccountHandler) retryAfter(email string) time.Duration {
	now := time.Now()
	h.mu.Lock()
	defer h.mu.Unlock()
	if !now.Before(h.global.until) {
		h.global = rateWindow{until: now.Add(time.Minute)}
	}
	if h.global.count >= 60 {
		return h.global.until.Sub(now)
	}
	h.global.count++
	if !now.Before(h.pruneAfter) {
		for key, window := range h.accounts {
			if !now.Before(window.until) {
				delete(h.accounts, key)
			}
		}
		h.pruneAfter = now.Add(time.Minute)
	}
	normalized, _ := business.NormalizeEmail(email)
	key := sha256.Sum256([]byte(normalized))
	window := h.accounts[key]
	if !now.Before(window.until) {
		window = rateWindow{until: now.Add(10 * time.Minute)}
	}
	if window.count >= 8 {
		return window.until.Sub(now)
	}
	window.count++
	h.accounts[key] = window
	return 0
}

type accountInput struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (h *AccountHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !platform.AccountRoute(r) {
		platform.Error(w, 404, "NOT_FOUND", "Ruta inexistente.")
		return
	}
	r.Pattern = r.Method + " " + r.URL.Path
	if r.Method == http.MethodPost {
		media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || media != "application/json" || r.Header.Get("Sec-Fetch-Site") == "cross-site" {
			platform.Error(w, 415, "INVALID_INPUT", "Se requiere una solicitud JSON del sitio.")
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 16384)
	}
	var token string
	if cookie, err := r.Cookie(platform.RefreshCookie); err == nil {
		token = cookie.Value
	}
	switch r.URL.Path {
	case "/v1/auth/register":
		var input business.Registration
		if platform.Decode(w, r, &input) != nil {
			accountError(w, business.ErrAccountInput)
			return
		}
		if !h.acquire(w, input.Email) {
			return
		}
		defer func() { <-h.hashSlots }()
		account, err := h.service.Register(r.Context(), input)
		if err != nil {
			accountError(w, err)
			return
		}
		account, refresh, expires, err := h.service.StartSession(r.Context(), account)
		h.finish(w, r, 201, account, token, refresh, expires, err)
	case "/v1/auth/login":
		var input accountInput
		if platform.Decode(w, r, &input) != nil {
			accountError(w, business.ErrAccountInput)
			return
		}
		if !h.acquire(w, input.Email) {
			return
		}
		defer func() { <-h.hashSlots }()
		account, nextToken, expires, err := h.service.Login(r.Context(), input.Email, input.Password)
		h.finish(w, r, 200, account, token, nextToken, expires, err)
	case "/v1/auth/refresh":
		account, next, expires, err := h.service.Refresh(r.Context(), token)
		h.finish(w, r, 200, account, "", next, expires, err)
	case "/v1/auth/logout":
		if err := h.service.Logout(r.Context(), token); err != nil {
			accountError(w, err)
			return
		}
		setAccountCookie(w, platform.AccountCookie, "", time.Unix(0, 0), -1)
		setAccountCookie(w, platform.RefreshCookie, "", time.Unix(0, 0), -1)
		w.WriteHeader(204)
	case "/v1/auth/me":
		cookie, err := r.Cookie(platform.AccountCookie)
		if err != nil {
			accountError(w, business.ErrAccountAuth)
			return
		}
		principal, err := platform.VerifyAccess(cookie.Value)
		if err != nil {
			accountError(w, business.ErrAccountAuth)
			return
		}
		account, err := h.service.Store.AccountByID(r.Context(), principal.App)
		if err != nil {
			accountError(w, err)
			return
		}
		platform.WriteJSON(w, 200, account)
	}
}

func (h *AccountHandler) acquire(w http.ResponseWriter, email string) bool {
	select {
	case h.hashSlots <- struct{}{}:
	default:
		// Both hash slots are busy: a momentary capacity limit, not an
		// attempt limit, so it is not reported as "too many attempts".
		w.Header().Set("Retry-After", "1")
		platform.Error(w, 503, "AUTH_BUSY", "El acceso está ocupado. Volvé a intentar en unos segundos.")
		return false
	}
	delay := h.retryAfter(email)
	if delay == 0 {
		return true
	}
	<-h.hashSlots
	w.Header().Set("Retry-After", strconv.FormatInt(int64((delay+time.Second-1)/time.Second), 10))
	platform.Error(w, 429, "AUTH_RATE_LIMITED", "Demasiados intentos. Volvé a intentar más tarde.")
	return false
}

func (h *AccountHandler) finish(w http.ResponseWriter, r *http.Request, status int, account business.Account, previous, refresh string, expires time.Time, err error) {
	if err != nil {
		accountError(w, err)
		return
	}
	access, until, err := h.signer.Issue(account.ID, account.Role)
	if err == nil && previous != "" {
		err = h.service.Logout(r.Context(), previous)
	}
	if err != nil {
		_ = h.service.Logout(r.Context(), refresh)
		accountError(w, err)
		return
	}
	setAccountCookie(w, platform.AccountCookie, access, until, 0)
	setAccountCookie(w, platform.RefreshCookie, refresh, expires, 0)
	platform.WriteJSON(w, status, account)
}

func setAccountCookie(w http.ResponseWriter, name, value string, expires time.Time, maxAge int) {
	path := "/"
	if name == platform.RefreshCookie {
		path = "/v1/auth/"
	}
	http.SetCookie(w, &http.Cookie{Name: name, Value: value, Path: path, Expires: expires,
		MaxAge: maxAge, HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode})
}

func accountError(w http.ResponseWriter, err error) {
	var field *business.FieldIssue
	if errors.As(err, &field) {
		status := 400
		if field.Duplicate {
			status = 409
		}
		platform.WriteJSON(w, status, map[string]string{"code": "INVALID_ACCOUNT_INPUT", "field": field.Field, "message": field.Message})
		return
	}
	switch {
	case errors.Is(err, business.ErrAccountInput):
		platform.Error(w, 400, "INVALID_ACCOUNT_INPUT", "Revisá el correo, los campos y la confirmación de contraseña.")
	case errors.Is(err, business.ErrAccountAuth):
		platform.Error(w, 401, "UNAUTHORIZED", "Credenciales inválidas o sesión vencida.")
	default:
		platform.Error(w, 503, "SERVICE_UNAVAILABLE", "El servicio de cuentas está temporalmente no disponible. Volvé a intentar.")
	}
}
