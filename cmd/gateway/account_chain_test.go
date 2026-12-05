package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Gerpeirone/Car-Cruds/internal/platform"
	"github.com/Gerpeirone/Car-Cruds/services/customers/business"
	"github.com/Gerpeirone/Car-Cruds/services/customers/presentation"
)

// memoryAccounts is a disposable account store for the HTTP chain tests.
type memoryAccounts struct {
	mu       sync.Mutex
	accounts map[string]business.Account
	hashes   map[string]string
	sessions map[string]struct {
		account string
		expires time.Time
	}
}

func newMemoryAccounts() *memoryAccounts {
	return &memoryAccounts{accounts: map[string]business.Account{}, hashes: map[string]string{}, sessions: map[string]struct {
		account string
		expires time.Time
	}{}}
}
func (m *memoryAccounts) InsertAccount(_ context.Context, a business.Account, hash string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.accounts[a.Email]; !ok {
		m.accounts[a.Email], m.hashes[a.Email] = a, hash
	}
	return nil
}
func (m *memoryAccounts) AccountByEmail(_ context.Context, email string) (business.Account, string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	a, ok := m.accounts[email]
	if !ok {
		return business.Account{}, "", business.ErrAccountAuth
	}
	return a, m.hashes[email], nil
}
func (m *memoryAccounts) InsertSession(_ context.Context, id string, digest []byte, expires time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sessions[string(digest)] = struct {
		account string
		expires time.Time
	}{id, expires}
	return nil
}
func (m *memoryAccounts) AccountByID(_ context.Context, id string) (business.Account, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, a := range m.accounts {
		if a.ID == id {
			return a, nil
		}
	}
	return business.Account{}, business.ErrAccountAuth
}
func (m *memoryAccounts) RotateSession(ctx context.Context, old, next []byte) (business.Account, time.Time, error) {
	m.mu.Lock()
	s, ok := m.sessions[string(old)]
	if !ok || !time.Now().Before(s.expires) {
		m.mu.Unlock()
		return business.Account{}, time.Time{}, business.ErrAccountAuth
	}
	delete(m.sessions, string(old))
	m.sessions[string(next)] = s
	m.mu.Unlock()
	a, err := m.AccountByID(ctx, s.account)
	return a, s.expires, err
}
func (m *memoryAccounts) DeleteSession(_ context.Context, digest []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.sessions, string(digest))
	return nil
}

func (m *memoryAccounts) expireAll() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for k, s := range m.sessions {
		s.expires = time.Now().Add(-time.Second)
		m.sessions[k] = s
	}
}

func TestAccountSessionAcrossGatewayCustomersAndFleet(t *testing.T) {
	pub, key, _ := ed25519.GenerateKey(rand.Reader)
	t.Setenv("JWT_SIGNING_SEED", hex.EncodeToString(key.Seed()))
	t.Setenv("JWT_PUBLIC_KEY", hex.EncodeToString(pub))
	signer, err := platform.NewAccessSigner()
	if err != nil {
		t.Fatal(err)
	}
	tokens := map[string]platform.Principal{"admin-fixture-token-not-real": {App: "operador", Role: "admin"}}
	store := newMemoryAccounts()
	customersMux := http.NewServeMux()
	customersMux.Handle("/v1/auth/", presentation.NewAccountHandler(business.Accounts{Store: store, TTL: time.Hour}, signer))
	customers := httptest.NewServer(platform.AuthMiddleware(customersMux, tokens, platform.PublicAccountRoute))
	defer customers.Close()
	vehicles := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !platform.RequireRole(w, r, "admin", "client", "service", "catalog") {
			return
		}
		platform.WriteJSON(w, 200, map[string]string{"path": r.URL.Path, "role": platform.PrincipalFrom(r.Context()).Role})
	})
	fleetServer := httptest.NewServer(platform.AuthMiddleware(vehicles, tokens))
	defer fleetServer.Close()
	other := httptest.NewServer(platform.AuthMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := r.Cookie(platform.RefreshCookie); err == nil {
			t.Error("refresh enviado a otro servicio")
		}
		platform.WriteJSON(w, 200, map[string]string{"user": platform.PrincipalFrom(r.Context()).CustomerID})
	}), tokens))
	defer other.Close()
	t.Setenv("CUSTOMERS_URL", customers.URL)
	t.Setenv("FLEET_URL", fleetServer.URL)
	t.Setenv("RENTALS_URL", other.URL)
	t.Setenv("EMPLOYEES_URL", other.URL)
	gw, _, err := handler()
	if err != nil {
		t.Fatal(err)
	}
	front := httptest.NewServer(platform.AuthMiddleware(gw, tokens, platform.PublicAccountRoute))
	defer front.Close()
	do := func(method, path, body string, cookie *http.Cookie) (int, string, *http.Response) {
		t.Helper()
		r, _ := http.NewRequest(method, front.URL+path, bytes.NewBufferString(body))
		if body != "" {
			r.Header.Set("Content-Type", "application/json")
		}
		if cookie != nil {
			r.AddCookie(cookie)
		}
		res, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var b bytes.Buffer
		_, _ = b.ReadFrom(res.Body)
		return res.StatusCode, b.String(), res
	}
	const password = "  Frase ficticia #1 de laboratorio  "
	register := `{"dni":"23456789","phone":"+5493511234567","firstName":"Ana","lastName":"Demo","email":" Ana@Example.TEST ","password":"` + password + `","passwordConfirmation":"` + password + `"}`
	if code, _, _ := do("POST", "/v1/auth/register", register, nil); code != 201 {
		t.Fatalf("registro=%d", code)
	}
	if code, _, _ := do("POST", "/v1/auth/login", `{"email":"ana@example.test","password":"incorrecta de prueba"}`, nil); code != 401 {
		t.Fatalf("contraseña incorrecta=%d", code)
	}
	code, body, res := do("POST", "/v1/auth/login", `{"email":"ANA@example.test ","password":"`+password+`"}`, nil)
	if code != 200 || strings.Contains(body, "password") || strings.Contains(body, "token") {
		t.Fatalf("login=%d %s", code, body)
	}
	var cookie *http.Cookie
	for _, c := range res.Cookies() {
		if c.Name == platform.AccountCookie {
			cookie = c
		}
	}
	if cookie == nil || !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteStrictMode || cookie.Path != "/" || cookie.Domain != "" || !cookie.Expires.After(time.Now().Add(14*time.Minute)) {
		t.Fatalf("cookie=%+v", cookie)
	}
	var me business.Account
	if code, body, _ := do("GET", "/v1/auth/me", "", cookie); code != 200 || json.Unmarshal([]byte(body), &me) != nil || me.Email != "ana@example.test" || me.Role != "client" {
		t.Fatalf("me=%d %s", code, body)
	}
	for range 3 {
		for _, path := range []string{"/v1/vehicles/search?q=toyota", "/v1/vehicles?page=1", "/v1/vehicles/auto-001", "/v1/vehicles/auto_002-b"} {
			if code, body, _ := do("GET", path, "", cookie); code != 200 || !strings.Contains(body, `"role":"client"`) {
				t.Fatalf("%s=%d %s", path, code, body)
			}
		}
	}
	if code, _, _ := do("POST", "/v1/vehicles", "{}", cookie); code != 403 {
		t.Fatalf("alta sin permiso %d", code)
	}
	if code, _, _ := do("GET", "/v1/reservations", "", cookie); code != 200 {
		t.Fatal(code)
	}
	refresh := res.Cookies()[1]
	code, _, res = do("POST", "/v1/auth/refresh", "{}", refresh)
	if code != 200 {
		t.Fatal(code)
	}
	if code, _, _ := do("POST", "/v1/auth/refresh", "{}", refresh); code != 401 {
		t.Fatal(code)
	}
	refresh = res.Cookies()[1]
	if code, _, _ := do("POST", "/v1/auth/logout", "{}", refresh); code != 204 {
		t.Fatal(code)
	}
	if code, _, _ := do("POST", "/v1/auth/refresh", "{}", refresh); code != 401 {
		t.Fatal(code)
	}
}
