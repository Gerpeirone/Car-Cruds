package data

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"github.com/Gerpeirone/Car-Cruds/internal/platform"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Gerpeirone/Car-Cruds/services/customers/business"
	"github.com/Gerpeirone/Car-Cruds/services/customers/presentation"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestAccountsHTTPAndPersistence(t *testing.T) {
	pool, config := isolatedCustomers(t)
	ctx := context.Background()
	accounts := business.Accounts{Store: &Repository{Pool: pool}, TTL: time.Hour}
	pub, key, _ := ed25519.GenerateKey(rand.Reader)
	t.Setenv("JWT_SIGNING_SEED", hex.EncodeToString(key.Seed()))
	t.Setenv("JWT_PUBLIC_KEY", hex.EncodeToString(pub))
	signer, err := platform.NewAccessSigner()
	if err != nil {
		t.Fatal(err)
	}
	h := presentation.NewAccountHandler(accounts, signer)
	request := func(method, path, body string, cookie *http.Cookie, status int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s %s: HTTP %d; esperado %d; cuerpo %s", method, path, w.Code, status, w.Body)
		}
		return w
	}
	const password = "Frase ficticia 1 para pruebas #☕"
	const valid = `{"dni":"23456789","phone":"+5493511234567","firstName":"Ana","lastName":"Demo","email":" ANA@EXAMPLE.COM ","password":"` + password + `","passwordConfirmation":"` + password + `"}`
	for _, invalid := range []string{
		strings.Replace(valid, "ANA@EXAMPLE.COM", "sin correo", 1),
		strings.ReplaceAll(valid, password, "corta"),
		strings.Replace(valid, "23456789", "123", 1),
		strings.Replace(valid, "+5493511234567", "telefono", 1),
		strings.ReplaceAll(valid, password, "mayuscula123!"),
		strings.ReplaceAll(valid, password, "MAYUSCULA123!"),
		strings.ReplaceAll(valid, password, "SinNumero!!"),
		strings.ReplaceAll(valid, password, "SinSimbolo123"),
		strings.Replace(valid, password, "confirmacion diferente", 1),
		strings.TrimSuffix(valid, "}") + `,"role":"admin"}`,
	} {
		h = presentation.NewAccountHandler(accounts, signer)
		request("POST", "/v1/auth/register", invalid, nil, 400)
	}
	reg := request("POST", "/v1/auth/register", valid, nil, 201)
	request("GET", "/v1/auth/me", "", reg.Result().Cookies()[0], 200)
	var created business.Account
	if err := json.Unmarshal(reg.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	profile, err := (&Repository{Pool: pool}).Get(ctx, created.ID)
	if err != nil || !profile.RegisteredAccount || !profile.Active || profile.LicenseValidUntil != "" {
		t.Fatal("new account needs a real booking profile without invented license")
	}
	if err := Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}

	request("POST", "/v1/auth/register", strings.Replace(valid, "23456789", "23456788", 1), nil, 409)
	request("POST", "/v1/auth/register", strings.Replace(valid, "ANA@EXAMPLE.COM", "other@example.com", 1), nil, 409)
	request("GET", "/v1/auth/me", "", nil, 401)
	bad := request("POST", "/v1/auth/login", `{"email":"ana@example.com","password":"incorrecta"}`, nil, 401)
	unknown := request("POST", "/v1/auth/login", `{"email":"no-existe@example.com","password":"incorrecta"}`, nil, 401)
	if bad.Body.String() != unknown.Body.String() {
		t.Fatal("unknown email revealed by login")
	}
	login := request("POST", "/v1/auth/login", `{"email":"ana@example.com","password":"`+password+`"}`, nil, 200)
	cookie := login.Result().Cookies()[0]
	if !cookie.HttpOnly || !cookie.Secure || cookie.Path != "/" || cookie.Domain != "" ||
		cookie.SameSite != http.SameSiteStrictMode || !cookie.Expires.After(time.Now()) {
		t.Fatal("insecure session cookie")
	}
	var a business.Account
	if err := json.Unmarshal(login.Body.Bytes(), &a); err != nil || a.Email != "ana@example.com" || a.Role != "client" || a.FirstName != "Ana" ||
		strings.Contains(login.Body.String(), "password") {
		t.Fatalf("unexpected account response: %s", login.Body)
	}
	reopened, err := pgxpool.NewWithConfig(ctx, config.Copy())
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	h = presentation.NewAccountHandler(business.Accounts{Store: &Repository{Pool: reopened}, TTL: time.Hour}, signer)
	request("GET", "/v1/auth/me", "", cookie, 200)
	old := login.Result().Cookies()[1]
	rotated := request("POST", "/v1/auth/refresh", "{}", old, 200)
	request("POST", "/v1/auth/refresh", "{}", old, 401)
	next := rotated.Result().Cookies()[1]
	request("POST", "/v1/auth/logout", "{}", next, 204)
	request("POST", "/v1/auth/refresh", "{}", next, 401)
	login = request("POST", "/v1/auth/login", `{"email":"ana@example.com","password":"`+password+`"}`, nil, 200)
	cookie = login.Result().Cookies()[0]
	if _, err = pool.Exec(ctx, "UPDATE customer_sessions SET expires_at=now() - interval '1 second' WHERE account_id=$1", a.ID); err != nil {
		t.Fatal(err)
	}
	request("POST", "/v1/auth/refresh", "{}", login.Result().Cookies()[1], 401)
	for range 8 {
		request("POST", "/v1/auth/login", `{"email":"limite@example.com","password":"incorrecta"}`, nil, 401)
	}
	request("POST", "/v1/auth/login", `{"email":"LIMITE@example.com","password":"incorrecta"}`, nil, 429)
}

func TestConcurrentRegistrationAndPasswordHash(t *testing.T) {
	pool, _ := isolatedCustomers(t)
	ctx := context.Background()
	accounts := business.Accounts{Store: &Repository{Pool: pool}}
	password := strings.Repeat("frase ✦ ", 70) + "Terminación1"
	var jobs sync.WaitGroup
	for range 6 {
		jobs.Go(func() {
			if _, err := accounts.Register(ctx, business.Registration{FirstName: "Ana", LastName: "Demo", Email: "CONCURRENTE@example.com", Password: password, Confirmation: password, DNI: "23456789", Phone: "3511234567"}); err != nil {
				var issue *business.FieldIssue
				if !errors.As(err, &issue) || !issue.Duplicate {
					t.Error(err)
				}
			}
		})
	}
	jobs.Wait()
	var count int
	var hash string
	if err := pool.QueryRow(ctx, "SELECT count(*),min(password_hash) FROM customer_accounts WHERE email=$1", "concurrente@example.com").Scan(&count, &hash); err != nil {
		t.Fatal(err)
	}
	if count != 1 || !strings.HasPrefix(hash, "$argon2id$v=19$") || strings.Contains(hash, password) {
		t.Fatal("non-unique or unprotected account")
	}
	if _, err := accounts.Register(ctx, business.Registration{FirstName: "Ana", LastName: "Demo", Email: "otra@example.com", Password: password, Confirmation: password, DNI: "23456788", Phone: "3511234567"}); err != nil {
		t.Fatal(err)
	}
	var otherHash string
	if err := pool.QueryRow(ctx, "SELECT password_hash FROM customer_accounts WHERE email=$1", "otra@example.com").Scan(&otherHash); err != nil || otherHash == hash {
		t.Fatal("salt not unique")
	}
	accounts.TTL = time.Hour
	if _, _, _, err := accounts.Login(ctx, "concurrente@example.com", password); err != nil {
		t.Fatal("long password could not be verified")
	}
	if _, _, _, err := accounts.Login(ctx, "concurrente@example.com", password+"!"); err != business.ErrAccountAuth {
		t.Fatal("long password was truncated")
	}
}

// A repeated registration answers like a new one (no enumeration) but never
// replaces the stored account: the original password keeps working, and the
// address is normalized identically when registering and logging in.
func TestDuplicateRegistrationKeepsOriginalPasswordAndNormalizesLogin(t *testing.T) {
	pool, _ := isolatedCustomers(t)
	ctx := context.Background()
	accounts := business.Accounts{Store: &Repository{Pool: pool}, TTL: time.Hour}
	const original = "  Frase original #1 con espacios  "
	const other = "Otra frase ficticia #1 distinta"
	if _, err := accounts.Register(ctx, business.Registration{FirstName: "Ana", LastName: "Demo", Email: "Ana.Demo@Example.TEST", Password: original, Confirmation: original, DNI: "23456789", Phone: "3511234567"}); err != nil {
		t.Fatal(err)
	}
	var id, hash string
	if err := pool.QueryRow(ctx, "SELECT id::text, password_hash FROM customer_accounts WHERE email='ana.demo@example.test'").Scan(&id, &hash); err != nil {
		t.Fatal(err)
	}
	if _, err := accounts.Register(ctx, business.Registration{FirstName: "Otra", LastName: "Persona", Email: " ana.demo@example.test ", Password: other, Confirmation: other, DNI: "23456788", Phone: "3511234567"}); err == nil {
		t.Fatal("expected duplicate conflict")
	}
	var count int
	var afterID, afterHash, first string
	if err := pool.QueryRow(ctx, "SELECT count(*), min(id::text), min(password_hash), min(first_name) FROM customer_accounts WHERE email='ana.demo@example.test'").Scan(&count, &afterID, &afterHash, &first); err != nil {
		t.Fatal(err)
	}
	if count != 1 || afterID != id || afterHash != hash || first != "Ana" {
		t.Fatal("duplicate registration modified the existing account")
	}
	for _, email := range []string{"ana.demo@example.test", "  ANA.DEMO@EXAMPLE.TEST\t"} {
		if _, _, _, err := accounts.Login(ctx, email, original); err != nil {
			t.Fatalf("login %q with the original password: %v", email, err)
		}
	}
	for _, wrong := range []string{other, strings.TrimSpace(original), original + " "} {
		if _, _, _, err := accounts.Login(ctx, "ana.demo@example.test", wrong); err != business.ErrAccountAuth {
			t.Fatalf("password %q must not match: %v", wrong, err)
		}
	}
}
