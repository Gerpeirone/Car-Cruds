package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

const accessCookie = "__Host-carcruds-access"
const refreshCookie = "__Secure-carcruds-refresh"

// auth describe cómo se autentica una solicitud. Los valores nunca se imprimen.
type auth struct {
	bearer  string
	access  string
	refresh string
	headers map[string]string
}

func bearer(token string) auth { return auth{bearer: token} }

type user struct {
	ID, Email, password, Role string
	access, refresh           string
	mu                        sync.Mutex
}

func (u *user) session() auth {
	u.mu.Lock()
	defer u.mu.Unlock()
	return auth{access: u.access}
}

type reply struct {
	Status    int     `json:"status"`
	Code      string  `json:"code,omitempty"`
	Message   string  `json:"message,omitempty"`
	RequestID string  `json:"requestId"`
	Instance  string  `json:"instance,omitempty"`
	ElapsedMs float64 `json:"elapsedMs"`
	body      []byte
	cookies   []*http.Cookie
	transport bool
}

var httpClient = &http.Client{Timeout: 15 * time.Second,
	Transport:     &http.Transport{DialContext: (&net.Dialer{Timeout: 2 * time.Second}).DialContext, MaxIdleConnsPerHost: 512, MaxIdleConns: 512},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func loopbackURL(value string) bool {
	u, err := url.Parse(value)
	if err != nil || u.Scheme != "http" || u.User != nil || (u.Path != "" && u.Path != "/") {
		return false
	}
	ip := net.ParseIP(u.Hostname())
	return u.Hostname() == "localhost" || (ip != nil && ip.IsLoopback())
}

func (a *audit) do(ctx context.Context, method, path string, who auth, body any, key string) reply {
	var raw []byte
	switch v := body.(type) {
	case nil:
	case []byte:
		raw = v
	default:
		raw, _ = json.Marshal(v)
	}
	id := "audit-" + a.run + "-" + uuid.NewString()[:8]
	req, err := http.NewRequestWithContext(ctx, method, a.gateway+path, bytes.NewReader(raw))
	if err != nil {
		return reply{RequestID: id, transport: true}
	}
	req.Header.Set("X-Request-ID", id)
	if raw != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if key != "" {
		req.Header.Set("Idempotency-Key", key)
	}
	if who.bearer != "" {
		req.Header.Set("Authorization", "Bearer "+who.bearer)
	}
	var cookies []string
	if who.access != "" {
		cookies = append(cookies, accessCookie+"="+who.access)
	}
	if who.refresh != "" {
		cookies = append(cookies, refreshCookie+"="+who.refresh)
	}
	if len(cookies) > 0 {
		req.Header.Set("Cookie", strings.Join(cookies, "; "))
	}
	for k, v := range who.headers {
		req.Header.Set(k, v)
	}
	started := time.Now()
	resp, err := httpClient.Do(req)
	if err != nil {
		return reply{RequestID: id, transport: true, ElapsedMs: ms(time.Since(started))}
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	out := reply{Status: resp.StatusCode, RequestID: id, Instance: resp.Header.Get("X-Service-Instance"), ElapsedMs: ms(time.Since(started)), body: data, cookies: resp.Cookies()}
	var problem struct{ Code, Message string }
	if json.Unmarshal(data, &problem) == nil {
		out.Code, out.Message = problem.Code, problem.Message
	}
	return out
}

func ms(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }

func (r reply) decode(out any) error {
	if err := json.Unmarshal(r.body, out); err != nil {
		return fmt.Errorf("respuesta %d no decodificable", r.Status)
	}
	return nil
}

func (r reply) summary() string {
	if r.transport {
		return "transporte"
	}
	if r.Code != "" {
		return fmt.Sprintf("%d %s", r.Status, r.Code)
	}
	return fmt.Sprint(r.Status)
}

func (r reply) cookie(name string) string {
	for _, c := range r.cookies {
		if c.Name == name {
			return c.Value
		}
	}
	return ""
}

// register crea una cuenta real mediante el flujo público y conserva su sesión.
func (a *audit) register(ctx context.Context, label string) (*user, error) {
	suffix := a.run + strings.ReplaceAll(uuid.NewString()[:8], "-", "")
	pass := make([]byte, 12)
	_, _ = rand.Read(pass)
	password := "Audit#9" + hex.EncodeToString(pass)
	dni := fmt.Sprintf("%08d", 10000000+int(time.Now().UnixNano()%80000000))
	input := map[string]string{"firstName": "Auditoria", "lastName": strings.ToUpper(label[:1]) + label[1:], "email": "audit-" + label + "-" + suffix + "@example.test",
		"dni": dni, "phone": "3515550123", "password": password, "passwordConfirmation": password}
	for attempt := 0; attempt < 5; attempt++ {
		r := a.do(ctx, "POST", "/v1/auth/register", auth{}, input, "")
		if r.Status == 503 && r.Code == "AUTH_BUSY" || r.Status == 409 {
			input["dni"] = fmt.Sprintf("%08d", 10000000+int(time.Now().UnixNano()%80000000))
			_ = pause(ctx, time.Second)
			continue
		}
		if r.Status != 201 {
			return nil, fmt.Errorf("registro %s: %s", label, r.summary())
		}
		var account struct{ ID, Email, Role string }
		if err := r.decode(&account); err != nil {
			return nil, err
		}
		u := &user{ID: account.ID, Email: account.Email, Role: account.Role, password: password, access: r.cookie(accessCookie), refresh: r.cookie(refreshCookie)}
		if u.access == "" || u.refresh == "" {
			return nil, errors.New("registro sin cookies de sesión")
		}
		return u, nil
	}
	return nil, errors.New("registro no disponible tras reintentos")
}

func (a *audit) login(ctx context.Context, u *user) error {
	for attempt := 0; attempt < 5; attempt++ {
		r := a.do(ctx, "POST", "/v1/auth/login", auth{}, map[string]string{"email": u.Email, "password": u.password}, "")
		if r.Status == 503 && r.Code == "AUTH_BUSY" {
			_ = pause(ctx, time.Second)
			continue
		}
		if r.Status != 200 {
			return fmt.Errorf("login: %s", r.summary())
		}
		var account struct{ Role string }
		_ = r.decode(&account)
		u.mu.Lock()
		u.access, u.refresh, u.Role = r.cookie(accessCookie), r.cookie(refreshCookie), account.Role
		u.mu.Unlock()
		return nil
	}
	return errors.New("login no disponible tras reintentos")
}

// changeRole usa la credencial administrativa de aplicación y vuelve a iniciar
// sesión para obtener un JWT con el rol nuevo.
func (a *audit) changeRole(ctx context.Context, u *user, role string) error {
	r := a.do(ctx, "PUT", "/v1/admin/accounts/"+u.ID, bearer(a.admin), map[string]string{"expectedRole": u.Role, "role": role}, "")
	if r.Status != 200 {
		return fmt.Errorf("cambio de rol: %s", r.summary())
	}
	u.Role = role
	return a.login(ctx, u)
}

// demote restablece el rol client de una cuenta de prueba al terminar.
func (a *audit) demote(u *user) func(context.Context) error {
	return func(ctx context.Context) error {
		if u.Role == "client" {
			return nil
		}
		r := a.do(ctx, "PUT", "/v1/admin/accounts/"+u.ID, bearer(a.admin), map[string]string{"expectedRole": u.Role, "role": "client"}, "")
		if r.Status == 409 && r.Code == "CONFLICT" && u.Role == "admin" {
			// Regla del producto: debe conservarse al menos un administrador.
			a.info("cleanup", "ultimo_administrador_conservado", fmt.Sprintf("la cuenta de prueba %s quedó como único administrador del entorno: %s", u.ID, r.summary()), nil)
			return nil
		}
		if r.Status != 200 {
			return fmt.Errorf("no se restableció el rol client de la cuenta de prueba %s: %s", u.ID, r.summary())
		}
		u.Role = "client"
		return nil
	}
}

type claims struct {
	jwt.RegisteredClaims
	Role string `json:"role"`
}

// mint firma un JWT con la clave local indicada. Se usa únicamente para
// fabricar tokens inválidos o vencidos y un control positivo; nunca se imprime.
func mint(seed []byte, subject, role, issuer, audience string, issued, expires time.Time) string {
	c := claims{jwt.RegisteredClaims{Subject: subject, Issuer: issuer, Audience: jwt.ClaimStrings{audience}, IssuedAt: jwt.NewNumericDate(issued), ExpiresAt: jwt.NewNumericDate(expires)}, role}
	token, _ := jwt.NewWithClaims(jwt.SigningMethodEdDSA, c).SignedString(ed25519.NewKeyFromSeed(seed))
	return token
}

func randomSeed() []byte {
	b := make([]byte, ed25519.SeedSize)
	_, _ = rand.Read(b)
	return b
}

// tamper reemplaza el rol del payload conservando la firma original.
func tamper(token, role string) string {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return token
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return token
	}
	var payload map[string]any
	if json.Unmarshal(raw, &payload) != nil {
		return token
	}
	payload["role"] = role
	changed, _ := json.Marshal(payload)
	parts[1] = base64.RawURLEncoding.EncodeToString(changed)
	return strings.Join(parts, ".")
}

// unsigned construye un token alg=none con el mismo payload.
func unsigned(token string) string {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return token
	}
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none","typ":"JWT"}`))
	return header + "." + parts[1] + "."
}
