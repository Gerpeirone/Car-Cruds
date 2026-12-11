package httpapi

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Gerpeirone/Car-Cruds/internal/platform"
	"github.com/Gerpeirone/Car-Cruds/services/rentals/application"
	"github.com/Gerpeirone/Car-Cruds/services/rentals/domain"
)

// memoryRepo keeps reservations in memory and filters them with the same
// domain rules the PostgreSQL adapter applies (Scope.Includes, CanRead).
type memoryRepo struct {
	application.Repository
	mu   sync.Mutex
	rows map[string]domain.Reservation
}

type memoryTx struct{ repo *memoryRepo }

func (tx memoryTx) Reserve(_ context.Context, r domain.Reservation) *domain.Problem {
	tx.repo.rows[r.ID] = r
	return nil
}
func (m *memoryRepo) LookupResult(context.Context, string, string, string) (application.Result, bool, error) {
	return application.Result{}, false, nil
}
func (m *memoryRepo) ExecuteOnce(ctx context.Context, _, _, _ string, fn func(context.Context, application.UnitOfWork) (application.Result, error)) (application.Result, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return fn(ctx, memoryTx{m})
}
func (m *memoryRepo) Get(_ context.Context, id string) (domain.Reservation, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.rows[id]
	if !ok {
		return r, domain.Fail("NOT_FOUND", "Reserva inexistente.")
	}
	return r, nil
}
func (m *memoryRepo) List(_ context.Context, scope domain.Scope, page, pageSize int) ([]domain.Reservation, int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var items []domain.Reservation
	for _, r := range m.rows {
		if scope.Includes(r) {
			items = append(items, r)
		}
	}
	from := min((page-1)*pageSize, len(items))
	return items[from:min(from+pageSize, len(items))], int64(len(items)), nil
}
func (m *memoryRepo) Transition(_ context.Context, actor domain.Actor, id string, next domain.Status) (domain.Reservation, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.rows[id]
	if !ok || !actor.CanRead(r) {
		return domain.Reservation{}, domain.Fail("NOT_FOUND", "Reserva inexistente.")
	}
	changed, p := r.Transition(next)
	if p != nil {
		return r, p
	}
	m.rows[id] = changed
	return changed, nil
}

type activeDeps struct{}

func (activeDeps) Get(_ context.Context, id string) (domain.Customer, error) {
	return domain.Customer{ID: id, Active: true}, nil
}
func (activeDeps) Quote(_ context.Context, id string) (domain.Quote, error) {
	return domain.Quote{VehicleID: id, Active: true, DailyRateMinor: 5000000, Currency: "ARS"}, nil
}

// Regression of "Mis alquileres" without the reservation an operator made for
// the driver: the operator panel uses its staff session, so the reservation
// is stored with OwnerApp = staff account, and the driver's session (App =
// driver account) received 404 by code and an empty list.
func TestAdministrativeReservationVisibleToItsDriver(t *testing.T) {
	const driverID, otherID, staffID = "4f6c1d2e-driver", "9a8b7c6d-other", "1b2c3d4e-staff"
	repo := &memoryRepo{rows: map[string]domain.Reservation{
		// Created before this fix with the static operator credential: the
		// stored row is read as it is, without any data change.
		"legacy-operador": {ID: "legacy-operador", OwnerApp: "operador", VehicleID: "auto-9", CustomerID: driverID, Status: domain.Reserved, Period: domain.Period{StartsOn: "2030-03-01", EndsOn: "2030-03-03", Days: 2}, Currency: "ARS"},
		// Created by a third-party client application for the same driver.
		"third-party": {ID: "third-party", OwnerApp: "cliente-demo", VehicleID: "auto-8", CustomerID: driverID, Status: domain.Reserved, Period: domain.Period{StartsOn: "2030-04-01", EndsOn: "2030-04-03", Days: 2}, Currency: "ARS"},
	}}
	seq := 0
	svc := &application.Service{Repo: repo, Customers: activeDeps{}, Fleet: activeDeps{},
		Now:   func() time.Time { return time.Date(2030, 1, 1, 12, 0, 0, 0, time.UTC) },
		NewID: func() string { seq++; return "res-admin-" + strconv.Itoa(seq) }}
	h := &Handler{Service: svc}
	session := func(id, role string) platform.Principal {
		// Same principal platform.VerifyAccess derives from a user JWT.
		return platform.Principal{App: id, Role: role, CustomerID: id, AccountID: id}
	}
	call := func(p platform.Principal, method, path, body string) (int, map[string]any) {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Idempotency-Key", "admin-booking-"+path)
		r = r.WithContext(platform.WithPrincipal(r.Context(), p))
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		var out map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body)
		}
		return w.Code, out
	}
	listIDs := func(out map[string]any) map[string]bool {
		ids := map[string]bool{}
		for _, v := range out["items"].([]any) {
			item := v.(map[string]any)
			ids[item["id"].(string)] = true
		}
		return ids
	}

	staff, driver, other := session(staffID, "admin"), session(driverID, "client"), session(otherID, "client")
	code, created := call(staff, "POST", "/v1/reservations", `{"vehicleId":"auto-1","customerId":"`+driverID+`","startsOn":"2030-02-01","endsOn":"2030-02-04","expectedTotalMinor":15000000}`)
	if code != 201 || created["customerId"] != driverID {
		t.Fatalf("alta administrativa: %d %v", code, created)
	}
	id := created["id"].(string)
	if repo.rows[id].OwnerApp != staffID {
		t.Fatalf("la reserva debe conservar quién la creó: %+v", repo.rows[id])
	}

	// The driver reads it by code, through both routes.
	for _, path := range []string{"/v1/me/reservations/" + id, "/v1/reservations/" + id} {
		if code, out := call(driver, "GET", path, ""); code != 200 || out["id"] != id || out["customerId"] != driverID {
			t.Fatalf("conductor %s: %d %v", path, code, out)
		}
	}
	// And lists it in "Mis alquileres", with the earlier operator reservation
	// and without the one the third-party application created.
	code, out := call(driver, "GET", "/v1/me/reservations?page=1&pageSize=20", "")
	if ids := listIDs(out); code != 200 || out["total"] != float64(2) || !ids[id] || !ids["legacy-operador"] || ids["third-party"] {
		t.Fatalf("Mis alquileres: %d %v", code, out)
	}
	if code, out := call(driver, "GET", "/v1/me/reservations/third-party", ""); code != 404 {
		t.Fatalf("reserva de aplicación tercera expuesta: %d %v", code, out)
	}

	// Another driver can neither read nor list it, nor widen the scope.
	if code, out := call(other, "GET", "/v1/me/reservations/"+id, ""); code != 404 || out["code"] != "NOT_FOUND" {
		t.Fatalf("otro conductor por código: %d %v", code, out)
	}
	if code, out := call(other, "GET", "/v1/me/reservations?page=1&pageSize=20", ""); code != 200 || len(listIDs(out)) != 0 {
		t.Fatalf("otro conductor listado: %d %v", code, out)
	}
	if code, out := call(other, "GET", "/v1/reservations?customerId="+driverID, ""); code != 403 || out["code"] != "FORBIDDEN" {
		t.Fatalf("otro conductor amplió el alcance: %d %v", code, out)
	}
	if code, _ := call(other, "DELETE", "/v1/me/reservations/"+id, ""); code != 404 {
		t.Fatalf("otro conductor canceló: %d", code)
	}
	// The third-party client credential keeps its isolation.
	thirdParty := platform.Principal{App: "cliente-demo", Role: "client", CustomerID: driverID}
	if code, _ := call(thirdParty, "GET", "/v1/reservations/"+id, ""); code != 404 {
		t.Fatalf("aplicación tercera leyó una reserva ajena: %d", code)
	}
	// The staff member's own account does not see drivers it served.
	if code, _ := call(staff, "GET", "/v1/me/reservations/"+id, ""); code != 404 {
		t.Fatalf("ámbito personal del operador ampliado: %d", code)
	}
	// Pickup remains an operational action.
	if code, _ := call(driver, "POST", "/v1/reservations/"+id+"/pickup", ""); code != 403 {
		t.Fatalf("conductor registró el retiro: %d", code)
	}
	// The administrative view is unchanged: the operator lists every row.
	code, out = call(staff, "GET", "/v1/reservations?customerId="+driverID+"&page=1&pageSize=20", "")
	if ids := listIDs(out); code != 200 || len(ids) != 3 || !ids["third-party"] {
		t.Fatalf("vista administrativa: %d %v", code, out)
	}
	// The driver may cancel a reservation made in its name, as its own.
	if code, out := call(driver, "DELETE", "/v1/me/reservations/"+id, ""); code != 200 || out["status"] != "CANCELLED" {
		t.Fatalf("cancelación del conductor: %d %v", code, out)
	}
}
