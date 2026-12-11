package presentation

import (
	"context"
	"encoding/json"
	"github.com/Gerpeirone/Car-Cruds/internal/platform"
	"github.com/Gerpeirone/Car-Cruds/services/customers/business"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCustomerOwnershipAndRoleGuards(t *testing.T) {
	h := platform.AuthMiddleware(&Handler{Service: &business.Service{}}, map[string]platform.Principal{"client": {App: "client", Role: "client", CustomerID: "cli-001"}, "gym": {App: "gym", Role: "gym"}})
	for _, test := range []struct {
		method, path, token string
		status              int
	}{{"GET", "/v1/customers/cli-other", "client", 404}, {"GET", "/v1/customers/cli-001", "gym", 403}, {"GET", "/v1/customers", "client", 403}, {"POST", "/v1/customers", "client", 403}, {"GET", "/v1/customers/cli-001", "", 401}} {
		r := httptest.NewRequest(test.method, test.path, strings.NewReader(`{}`))
		if test.token != "" {
			r.Header.Set("Authorization", "Bearer "+test.token)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != test.status {
			t.Fatal(test, w.Code, w.Body.String())
		}
	}
}

func TestCustomerPatternDoesNotExposeIdentifier(t *testing.T) {
	h := platform.AuthMiddleware(&Handler{Service: &business.Service{}}, map[string]platform.Principal{"gym": {App: "gym", Role: "gym"}})
	for _, id := range []string{"cli-first", "cli-second"} {
		r := httptest.NewRequest("GET", "/v1/customers/"+id, nil)
		r.Header.Set("Authorization", "Bearer gym")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 403 || r.Pattern != "GET /v1/customers/{id}" {
			t.Fatal(w.Code, r.Pattern)
		}
	}
}

func TestAccountAdministrationRequiresAdministrator(t *testing.T) {
	h := &AccountAdminHandler{}
	for _, role := range []string{"client", "employee"} {
		for _, method := range []string{"GET", "PUT"} {
			r := httptest.NewRequest(method, "/v1/admin/accounts", strings.NewReader("{}"))
			r = r.WithContext(platform.WithPrincipal(r.Context(), platform.Principal{Role: role, App: "account"}))
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != 403 {
				t.Fatal(role, method, w.Code)
			}
		}
	}
}

// listRepo records the query the handler sends to the business layer.
type listRepo struct {
	business.Repository
	got []business.CustomerQuery
}

func (r *listRepo) List(_ context.Context, q business.CustomerQuery) ([]business.Customer, error) {
	r.got = append(r.got, q)
	return []business.Customer{{ID: "4f6c1d2e-nuevo", Name: "Cliente Nuevo", Active: true, Version: 1}}, nil
}

// The booking form searches active drivers by name or identifier instead of
// reading only the first page; unknown or repeated parameters are refused.
func TestCustomerListSearchParameters(t *testing.T) {
	repo := &listRepo{}
	h := platform.AuthMiddleware(&Handler{Service: &business.Service{Repo: repo}}, map[string]platform.Principal{"admin": {App: "operador", Role: "admin"}})
	for _, test := range []struct {
		query  string
		status int
		want   business.CustomerQuery
	}{
		{"", 200, business.CustomerQuery{Page: 1}},
		{"?page=2", 200, business.CustomerQuery{Page: 2}},
		{"?q=%20nuevo%20&active=true", 200, business.CustomerQuery{Page: 1, Search: "nuevo", ActiveOnly: true}},
		{"?q=4f6c&page=3", 200, business.CustomerQuery{Page: 3, Search: "4f6c"}},
		{"?active=false", 400, business.CustomerQuery{}},
		{"?active=yes", 400, business.CustomerQuery{}},
		{"?q=a&q=b", 400, business.CustomerQuery{}},
		{"?search=a", 400, business.CustomerQuery{}},
		{"?q=" + strings.Repeat("x", business.MaxSearch+1), 400, business.CustomerQuery{}},
		{"?page=0", 400, business.CustomerQuery{}},
	} {
		repo.got = nil
		r := httptest.NewRequest("GET", "/v1/customers"+test.query, nil)
		r.Header.Set("Authorization", "Bearer admin")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != test.status {
			t.Fatalf("%s: %d %s", test.query, w.Code, w.Body)
		}
		if test.status == 200 {
			var body struct {
				Items []Customer `json:"items"`
			}
			if len(repo.got) != 1 || repo.got[0] != test.want || json.Unmarshal(w.Body.Bytes(), &body) != nil || len(body.Items) != 1 {
				t.Fatalf("%s: consulta %+v, respuesta %s", test.query, repo.got, w.Body)
			}
		} else if len(repo.got) != 0 {
			t.Fatalf("%s: consulta inválida llegó al repositorio", test.query)
		}
	}
}
