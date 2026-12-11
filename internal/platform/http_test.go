package platform

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAuthCannotSpoofPrincipal(t *testing.T) {
	h := AuthMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := PrincipalFrom(r.Context())
		if p.Role != "gym" || p.App != "gym-test" {
			t.Errorf("principal inesperado: %+v", p)
		}
		if RequireRole(w, r, "admin") {
			t.Error("se aceptó escalamiento de permisos")
		}
	}), map[string]Principal{"valid": {App: "gym-test", Role: "gym"}})
	req := httptest.NewRequest("GET", "/v1/employees", nil)
	req.Header.Set("Authorization", "Bearer valid")
	req.Header.Set("X-Role", "admin")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != 403 {
		t.Fatalf("status %d", w.Code)
	}
	w = httptest.NewRecorder()
	req.Header.Set("Authorization", "Bearer invalid")
	h.ServeHTTP(w, req)
	if w.Code != 401 {
		t.Fatalf("status %d", w.Code)
	}
}

func TestInvalidGymExpirationFailsConfiguration(t *testing.T) {
	t.Setenv("AUTH_ADMIN_TOKEN", strings.Repeat("a", 24))
	t.Setenv("AUTH_SERVICE_TOKEN", strings.Repeat("s", 24))
	t.Setenv("AUTH_CLIENT_TOKEN", "")
	t.Setenv("AUTH_GYM_TOKEN", strings.Repeat("g", 24))
	t.Setenv("AUTH_GYM_TOKEN_EXPIRES_AT", "2026-11-10")
	if _, err := TokensFromEnv(); err == nil {
		t.Fatal("accepted expiration without time or zone")
	}
	t.Setenv("AUTH_GYM_TOKEN_EXPIRES_AT", "")
	if _, err := TokensFromEnv(); err != nil {
		t.Fatalf("legacy local token configuration: %v", err)
	}
}
func TestDecodeRejectsAmbiguousBodies(t *testing.T) {
	for _, body := range []string{`{"a":1} {"a":2}`, `{"unknown":1}`, `{"a":1,"a":2}`, `{"A":1}`, `null`, strings.Repeat("x", (1<<20)+1)} {
		var out struct {
			A int `json:"a"`
		}
		r := httptest.NewRequest("POST", "/", strings.NewReader(body))
		if Decode(httptest.NewRecorder(), r, &out) == nil {
			t.Fatal("se aceptó una entrada inválida")
		}
	}
}

// The static credentials keep their principals after the table refactor, and
// ClientApplications names exactly the applications configured with role
// client: the ones whose reservations stay isolated from personal accounts.
func TestStaticPrincipalsAndClientApplications(t *testing.T) {
	values := map[string]string{"AUTH_ADMIN_TOKEN": "a", "AUTH_CLIENT_TOKEN": "c", "AUTH_GYM_TOKEN": "g", "AUTH_SERVICE_TOKEN": "s"}
	for key, letter := range values {
		t.Setenv(key, strings.Repeat(letter, 24))
	}
	t.Setenv("AUTH_GYM_TOKEN_EXPIRES_AT", "")
	t.Setenv("AUTH_CLIENT_CUSTOMER_ID", "cli-777")
	tokens, err := TokensFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]Principal{
		"AUTH_ADMIN_TOKEN":   {App: "operador", Role: "admin"},
		"AUTH_CLIENT_TOKEN":  {App: "cliente-demo", Role: "client", CustomerID: "cli-777"},
		"AUTH_GYM_TOKEN":     {App: "gimnasio-pablo", Role: "gym"},
		"AUTH_SERVICE_TOKEN": {App: "car-cruds", Role: "service"},
	}
	if len(tokens) != len(want) {
		t.Fatalf("tokens: %+v", tokens)
	}
	clients := map[string]bool{}
	for key, p := range want {
		if got := tokens[strings.Repeat(values[key], 24)]; got != p {
			t.Fatalf("%s: %+v, want %+v", key, got, p)
		}
		if p.Role == "client" {
			clients[p.App] = true
		}
	}
	apps := ClientApplications()
	if len(apps) != len(clients) {
		t.Fatalf("client applications: %v", apps)
	}
	for _, app := range apps {
		if !clients[app] {
			t.Fatalf("client applications: %v", apps)
		}
	}
}
