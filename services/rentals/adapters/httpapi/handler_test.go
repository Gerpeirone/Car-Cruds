package httpapi

import (
	"context"
	"encoding/json"
	"github.com/Gerpeirone/Car-Cruds/internal/platform"
	"github.com/Gerpeirone/Car-Cruds/services/rentals/application"
	"github.com/Gerpeirone/Car-Cruds/services/rentals/domain"
	"go.opentelemetry.io/otel/trace"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGuardedRequestsDoNotReachPersistence(t *testing.T) {
	h := platform.AuthMiddleware(&Handler{Service: &application.Service{}}, map[string]platform.Principal{"client": {App: "client", Role: "client", CustomerID: "cli-001"}, "gym": {App: "gym", Role: "gym"}})
	valid := `{"vehicleId":"auto-001","customerId":"cli-other","startsOn":"2030-01-01","endsOn":"2030-01-04","expectedTotalMinor":15000000}`
	for _, test := range []struct {
		token, body, content string
		status               int
		code                 string
	}{{"", valid, "application/json", 401, "UNAUTHORIZED"}, {"gym", valid, "application/json", 403, "FORBIDDEN"}, {"client", valid, "text/plain", 415, "UNSUPPORTED_MEDIA_TYPE"}, {"client", valid, "application/json", 403, "FORBIDDEN"}, {"client", `{"vehicleId":"a","vehicleId":"b"}`, "application/json", 400, "INVALID_INPUT"}} {
		r := httptest.NewRequest("POST", "/v1/reservations", strings.NewReader(test.body))
		r.Header.Set("Content-Type", test.content)
		r.Header.Set("Idempotency-Key", "guard")
		if test.token != "" {
			r.Header.Set("Authorization", "Bearer "+test.token)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		var body map[string]any
		json.Unmarshal(w.Body.Bytes(), &body)
		if w.Code != test.status || body["code"] != test.code {
			t.Fatal(w.Code, w.Body.String())
		}
	}
}

var _ http.Handler = (*Handler)(nil)

func TestKnownPatternsRemainStableAcrossResourceIDs(t *testing.T) {
	h := platform.AuthMiddleware(&Handler{Service: &application.Service{}}, map[string]platform.Principal{"gym": {App: "gym", Role: "gym"}})
	for _, test := range []struct{ method, path, want string }{{"GET", "/v1/reservations/res-a", "GET /v1/reservations/{id}"}, {"GET", "/v1/reservations/res-b", "GET /v1/reservations/{id}"}, {"POST", "/v1/reservations/res-a/pickup", "POST /v1/reservations/{id}/pickup"}, {"POST", "/v1/maintenance", "POST /v1/maintenance"}, {"GET", "/v1/availability", "GET /v1/availability"}} {
		r := httptest.NewRequest(test.method, test.path, nil)
		r.Header.Set("Authorization", "Bearer gym")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 403 || r.Pattern != test.want {
			t.Fatalf("status=%d pattern=%q want=%q", w.Code, r.Pattern, test.want)
		}
	}
}

func TestListReservationsValidatesQueryBeforePersistence(t *testing.T) {
	h := platform.AuthMiddleware(&Handler{Service: &application.Service{}}, map[string]platform.Principal{
		"client": {App: "client", Role: "client", CustomerID: "cli-001"}, "admin": {App: "op", Role: "admin"}, "gym": {App: "gym", Role: "gym"}})
	for _, test := range []struct {
		token, query string
		status       int
		code         string
	}{
		{"", "", 401, "UNAUTHORIZED"},
		{"gym", "", 403, "FORBIDDEN"},
		{"client", "?customerId=cli-002", 403, "FORBIDDEN"},
		{"client", "?status=RESERVED", 400, "INVALID_INPUT"},
		{"client", "?page=1&page=2", 400, "INVALID_INPUT"},
		{"client", "?page=01", 400, "INVALID_INPUT"},
		{"client", "?pageSize=51", 400, "INVALID_INPUT"},
		{"admin", "", 400, "INVALID_INPUT"},
	} {
		r := httptest.NewRequest("GET", "/v1/reservations"+test.query, nil)
		if test.token != "" {
			r.Header.Set("Authorization", "Bearer "+test.token)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		var body map[string]any
		json.Unmarshal(w.Body.Bytes(), &body)
		if w.Code != test.status || body["code"] != test.code {
			t.Fatalf("%s %s: %d %s", test.token, test.query, w.Code, w.Body)
		}
	}
}

type observedRepository struct {
	application.Repository
	reservation   domain.Reservation
	expectedTrace trace.TraceID
}

func (r observedRepository) check(ctx context.Context) {
	if trace.SpanContextFromContext(ctx).TraceID() != r.expectedTrace {
		panic("trace context lost")
	}
}
func (r observedRepository) LookupResult(ctx context.Context, _, _, _ string) (application.Result, bool, error) {
	r.check(ctx)
	return application.Result{Reservation: &r.reservation}, true, nil
}
func (r observedRepository) Get(ctx context.Context, _ string) (domain.Reservation, error) {
	r.check(ctx)
	return r.reservation, nil
}
func (r observedRepository) List(ctx context.Context, _ domain.Scope, _, _ int) ([]domain.Reservation, int64, error) {
	r.check(ctx)
	return []domain.Reservation{r.reservation}, 1, nil
}
func TestSuccessfulPersonalRoutesExposePatternOnOriginalRequest(t *testing.T) {
	tid := trace.TraceID{1}
	repo := observedRepository{expectedTrace: tid, reservation: domain.Reservation{ID: "res-one", OwnerApp: "account-one", CustomerID: "account-one", VehicleID: "auto-one", Status: domain.Reserved, Period: domain.Period{StartsOn: "2030-01-02", EndsOn: "2030-01-05", Days: 3}, Currency: "ARS", DailyRateMinor: 100, TotalMinor: 300}}
	h := &Handler{Service: &application.Service{Repo: repo}}
	for _, tc := range []struct {
		method, path, pattern string
		status                int
	}{
		{"POST", "/v1/me/reservations", "POST /v1/me/reservations", 201},
		{"GET", "/v1/me/reservations", "GET /v1/me/reservations", 200},
		{"GET", "/v1/me/reservations/res-one", "GET /v1/me/reservations/{id}", 200},
	} {
		req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(`{"vehicleId":"auto-one","startsOn":"2030-01-02","endsOn":"2030-01-05","expectedTotalMinor":300}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", "pattern-test")
		req.Header.Set("X-Request-ID", "correlation-pattern-test")
		ctx := trace.ContextWithSpanContext(req.Context(), trace.NewSpanContext(trace.SpanContextConfig{TraceID: tid, SpanID: trace.SpanID{1}}))
		req = req.WithContext(platform.WithPrincipal(ctx, platform.Principal{App: "account-one", AccountID: "account-one", CustomerID: "account-one", Role: "client"}))
		out := httptest.NewRecorder()
		h.ServeHTTP(out, req)
		if out.Code != tc.status || req.Pattern != tc.pattern || req.URL.Path != tc.path || req.Header.Get("X-Request-ID") != "correlation-pattern-test" {
			t.Fatalf("%s: status=%d pattern=%q body=%s", tc.path, out.Code, req.Pattern, out.Body)
		}
	}
}
