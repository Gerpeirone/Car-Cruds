package platform

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"reflect"
	"strings"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
)

type Principal struct {
	App, Role, CustomerID string
	// AccountID is populated only by a verified user JWT.
	AccountID string
	expiresAt time.Time
}
type principalKey struct{}
type requestIDKey struct{}

func WithPrincipal(ctx context.Context, p Principal) context.Context {
	return context.WithValue(ctx, principalKey{}, p)
}
func PrincipalFrom(ctx context.Context) Principal {
	p, _ := ctx.Value(principalKey{}).(Principal)
	return p
}
func Env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
func UUID() string { return uuid.NewString() }

// applicationCredentials lists the static application credentials. User
// sessions (JWT) never use these application names: their App is the account.
var applicationCredentials = []struct{ key, app, role string }{
	{"AUTH_ADMIN_TOKEN", "operador", "admin"},
	{"AUTH_CLIENT_TOKEN", "cliente-demo", "client"},
	{"AUTH_GYM_TOKEN", "gimnasio-pablo", "gym"},
	{"AUTH_SERVICE_TOKEN", "car-cruds", "service"},
}

// ClientApplications names the third-party applications whose static
// credential acts as one driver (role client). Their reservations stay
// isolated to them, even from the driver's personal account.
func ClientApplications() []string {
	var apps []string
	for _, c := range applicationCredentials {
		if c.role == "client" {
			apps = append(apps, c.app)
		}
	}
	return apps
}

func TokensFromEnv() (map[string]Principal, error) {
	var gymExpiry time.Time
	if value := os.Getenv("AUTH_GYM_TOKEN_EXPIRES_AT"); value != "" {
		var err error
		gymExpiry, err = time.Parse(time.RFC3339, value)
		if err != nil || gymExpiry.IsZero() {
			return nil, errors.New("AUTH_GYM_TOKEN_EXPIRES_AT requiere una fecha RFC3339 válida")
		}
	}
	type credential struct {
		key       string
		principal Principal
	}
	entries := make([]credential, 0, len(applicationCredentials))
	for _, c := range applicationCredentials {
		p := Principal{App: c.app, Role: c.role}
		switch c.role {
		case "client":
			p.CustomerID = Env("AUTH_CLIENT_CUSTOMER_ID", "cli-001")
		case "gym":
			p.expiresAt = gymExpiry
		}
		entries = append(entries, credential{c.key, p})
	}
	tokens := make(map[string]Principal)
	for _, entry := range entries {
		value := os.Getenv(entry.key)
		if value == "" {
			if entry.principal.Role == "admin" || entry.principal.Role == "service" {
				return nil, errors.New("faltan credenciales de aplicación obligatorias")
			}
			continue
		}
		if len(value) < 24 {
			return nil, errors.New("las credenciales de aplicación deben tener al menos 24 caracteres")
		}
		if _, exists := tokens[value]; exists {
			return nil, errors.New("cada rol requiere una credencial diferente")
		}
		tokens[value] = entry.principal
	}
	return tokens, nil
}

func AuthMiddleware(next http.Handler, tokens map[string]Principal, cookieRoutes ...func(*http.Request) bool) http.Handler {
	protected := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for _, accepts := range cookieRoutes {
			if accepts(r) {
				next.ServeHTTP(w, r)
				return
			}
		}
		if cookie, err := r.Cookie(AccountCookie); err == nil && r.Header.Get("Authorization") == "" {
			p, err := VerifyAccess(cookie.Value)
			if err != nil {
				Error(w, 401, "UNAUTHORIZED", "Sesión vencida o inválida")
				return
			}
			*r = *r.WithContext(WithPrincipal(r.Context(), p))
			next.ServeHTTP(w, r)
			return
		}
		parts := strings.Fields(r.Header.Get("Authorization"))
		if len(parts) != 2 || parts[0] != "Bearer" {
			Error(w, 401, "UNAUTHORIZED", "Se requiere autenticación de aplicación")
			return
		}
		var principal Principal
		for token, p := range tokens {
			if subtle.ConstantTimeCompare([]byte(token), []byte(parts[1])) == 1 {
				principal = p
			}
		}
		if principal.App == "" || (!principal.expiresAt.IsZero() && !time.Now().Before(principal.expiresAt)) {
			Error(w, 401, "UNAUTHORIZED", "Credencial inválida")
			return
		}
		*r = *r.WithContext(WithPrincipal(r.Context(), principal))
		next.ServeHTTP(w, r)
	})
	guard := http.NewCrossOriginProtection()
	guard.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { Error(w, 403, "FORBIDDEN", "Origen no autorizado") }))
	return guard.Handler(protected)
}

func RequireRole(w http.ResponseWriter, r *http.Request, roles ...string) bool {
	p := PrincipalFrom(r.Context())
	for _, role := range roles {
		if p.Role == role {
			return true
		}
	}
	Error(w, 403, "FORBIDDEN", "La aplicación no tiene permiso para esta operación")
	return false
}

func WriteJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
func Error(w http.ResponseWriter, status int, code, message string) {
	WriteJSON(w, status, map[string]string{"code": code, "message": message})
}
func Decode(w http.ResponseWriter, r *http.Request, out any) error {
	defer r.Body.Close()
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		return errors.New("cuerpo JSON inválido o demasiado grande")
	}
	check := json.NewDecoder(bytes.NewReader(raw))
	check.UseNumber()
	value, err := uniqueJSON(check, 0)
	if err != nil {
		return err
	}
	object, ok := value.(map[string]any)
	if !ok {
		return errors.New("se requiere un objeto JSON")
	}
	if _, err = check.Token(); err != io.EOF {
		return errors.New("se admite un único objeto JSON")
	}
	typ := reflect.TypeOf(out)
	if typ != nil && typ.Kind() == reflect.Pointer {
		typ = typ.Elem()
	}
	if typ != nil && typ.Kind() == reflect.Struct {
		allowed := map[string]bool{}
		for i := 0; i < typ.NumField(); i++ {
			f := typ.Field(i)
			if !f.IsExported() {
				continue
			}
			name := strings.Split(f.Tag.Get("json"), ",")[0]
			if name == "-" {
				continue
			}
			if name == "" {
				name = f.Name
			}
			allowed[name] = true
		}
		for name := range object {
			if !allowed[name] {
				return errors.New("campo JSON desconocido")
			}
		}
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(out); err != nil {
		return errors.New("cuerpo JSON inválido o demasiado grande")
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return errors.New("se admite un único objeto JSON")
	}
	return nil
}

func uniqueJSON(decoder *json.Decoder, depth int) (any, error) {
	if depth > 32 {
		return nil, errors.New("JSON demasiado anidado")
	}
	token, err := decoder.Token()
	if err != nil {
		return nil, errors.New("JSON inválido")
	}
	if delimiter, ok := token.(json.Delim); ok {
		switch delimiter {
		case '{':
			object := map[string]any{}
			for decoder.More() {
				key, err := decoder.Token()
				if err != nil {
					return nil, errors.New("JSON inválido")
				}
				name, ok := key.(string)
				if !ok {
					return nil, errors.New("JSON inválido")
				}
				if _, exists := object[name]; exists {
					return nil, errors.New("campo JSON duplicado")
				}
				value, err := uniqueJSON(decoder, depth+1)
				if err != nil {
					return nil, err
				}
				object[name] = value
			}
			if closing, err := decoder.Token(); err != nil || closing != json.Delim('}') {
				return nil, errors.New("JSON inválido")
			}
			return object, nil
		case '[':
			var array []any
			for decoder.More() {
				value, err := uniqueJSON(decoder, depth+1)
				if err != nil {
					return nil, err
				}
				array = append(array, value)
			}
			if closing, err := decoder.Token(); err != nil || closing != json.Delim(']') {
				return nil, errors.New("JSON inválido")
			}
			return array, nil
		default:
			return nil, errors.New("JSON inválido")
		}
	}
	return token, nil
}
func NewHTTPClient(timeout time.Duration) *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.MaxIdleConnsPerHost = 32
	return &http.Client{Timeout: timeout, Transport: correlationTransport{otelhttp.NewTransport(transport)}}
}

type correlationTransport struct{ base http.RoundTripper }

func (t correlationTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	request := r.Clone(r.Context())
	if id, ok := r.Context().Value(requestIDKey{}).(string); ok {
		request.Header.Set("X-Request-ID", id)
	}
	return t.base.RoundTrip(request)
}
