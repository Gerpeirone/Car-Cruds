package postgres

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/Gerpeirone/Car-Cruds/internal/platform"
	"github.com/Gerpeirone/Car-Cruds/services/rentals/application"
	"github.com/Gerpeirone/Car-Cruds/services/rentals/domain"
)

// "Mis alquileres": a driver lists only the reservations of its own validated
// identity and application, cannot widen the scope with another customerId,
// and cancels only what the domain allows, once, even under concurrency.
func TestRealPostgresDriverListAndCancellationRules(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	svc := service(pool, &fixtureDeps{})
	today := time.Now().In(domain.Branch)
	day := func(n int) string { return today.AddDate(0, 0, n).Format("2006-01-02") }
	create := func(customer, start, end string, total int64) domain.Reservation {
		t.Helper()
		in := application.Create{VehicleID: "auto-001", CustomerID: customer, StartsOn: start, EndsOn: end, ExpectedTotalMinor: total}
		res, err := svc.Create(ctx, adminActor, "list-"+customer+"-"+start, in)
		if err != nil || res.Reservation == nil {
			t.Fatalf("create %s %s: %+v %v", customer, start, res, err)
		}
		return *res.Reservation
	}
	// The admin actor owns these rows; a driver credential sees reservations
	// created through its own application, as with GET /v1/reservations/{id}.
	driver := domain.Actor{App: "cliente-demo", Role: "client", CustomerID: "cli-001"}
	owned := func(r domain.Reservation) {
		t.Helper()
		if _, err := pool.Exec(ctx, "UPDATE rental_reservations SET owner_app=$2 WHERE id=$1", r.ID, driver.App); err != nil {
			t.Fatal(err)
		}
	}
	future := create("cli-001", day(10), day(12), 10000000)
	active := create("cli-001", day(0), day(2), 10000000)
	other := create("cli-002", day(20), day(23), 15000000)
	foreignApp := create("cli-001", day(30), day(31), 5000000)
	owned(future)
	owned(active)
	owned(other)
	if _, err := svc.Pickup(ctx, adminActor, active.ID); err != nil {
		t.Fatal(err)
	}

	page, err := svc.List(ctx, driver, "", 1, 20)
	if err != nil || page.Total != 2 || len(page.Items) != 2 || page.Items[0].ID != future.ID || page.Items[1].ID != active.ID {
		t.Fatalf("propias=%+v %v", page, err)
	}
	for _, r := range page.Items {
		if r.CustomerID != "cli-001" || r.ID == other.ID || r.ID == foreignApp.ID || r.Period.Days < 1 {
			t.Fatalf("fila ajena o incompleta: %+v", r)
		}
	}
	if _, err := svc.List(ctx, driver, "cli-002", 1, 20); err == nil || err.(*domain.Problem).Code != "FORBIDDEN" {
		t.Fatalf("otro conductor=%v", err)
	}
	if p, err := svc.List(ctx, driver, "", 2, 1); err != nil || len(p.Items) != 1 || p.Items[0].ID != active.ID || p.Total != 2 {
		t.Fatalf("paginado=%+v %v", p, err)
	}
	if _, err := svc.List(ctx, driver, "", 1, 51); err == nil {
		t.Fatal("pageSize sin límite")
	}
	if p, err := svc.List(ctx, adminActor, "cli-002", 1, 20); err != nil || p.Total != 1 || p.Items[0].ID != other.ID {
		t.Fatalf("admin=%+v %v", p, err)
	}
	if _, err := svc.List(ctx, adminActor, "", 1, 20); err == nil {
		t.Fatal("admin sin customerId")
	}
	if _, err := svc.List(ctx, domain.Actor{App: "gym", Role: "gym"}, "cli-001", 1, 20); err == nil {
		t.Fatal("rol sin permiso")
	}

	// A driver cannot cancel another driver's reservation: it looks absent.
	if _, err := svc.Cancel(ctx, driver, other.ID); err == nil || err.(*domain.Problem).Code != "NOT_FOUND" {
		t.Fatalf("cancelar ajena=%v", err)
	}
	// An ACTIVE rental is not cancelled: it is returned by the operator.
	if _, err := svc.Cancel(ctx, driver, active.ID); err == nil || err.(*domain.Problem).Code != "INVALID_STATE" {
		t.Fatalf("cancelar activa=%v", err)
	}
	// Concurrent and repeated cancellations have one effect and the same answer.
	var wg sync.WaitGroup
	errs := make(chan error, 6)
	for range 6 {
		wg.Go(func() {
			r, err := svc.Cancel(ctx, driver, future.ID)
			if err == nil && r.Status != domain.Cancelled {
				err = &domain.Problem{Code: "UNEXPECTED", Message: string(r.Status)}
			}
			errs <- err
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("cancelación concurrente=%v", err)
		}
	}
	var cancelled, free int
	if err := pool.QueryRow(ctx, "SELECT count(*) FILTER (WHERE status='CANCELLED'), (SELECT count(*) FROM rental_agenda WHERE reservation_id=$1 AND NOT occupied) FROM rental_reservations WHERE id=$1", future.ID).Scan(&cancelled, &free); err != nil || cancelled != 1 || free != 1 {
		t.Fatalf("estado=%d agenda liberada=%d %v", cancelled, free, err)
	}
	if again, err := svc.Cancel(ctx, driver, future.ID); err != nil || again.Status != domain.Cancelled {
		t.Fatalf("cancelación repetida=%+v %v", again, err)
	}
	if p, _ := svc.List(ctx, driver, "", 1, 20); p.Items[0].Status != domain.Cancelled || p.Items[1].Status != domain.Active {
		t.Fatalf("lista actualizada=%+v", p.Items)
	}
}

// Reservations an operator created for a driver from its staff session (or
// with the operator credential) appear in the driver's personal list and by
// code; those of other drivers and of a third-party client application do
// not. The SQL filter and domain.Scope.Includes must agree row by row.
func TestRealPostgresDriverAccountSeesAdministrativeReservations(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	svc := service(pool, &fixtureDeps{})
	today := time.Now().In(domain.Branch)
	day := func(n int) string { return today.AddDate(0, 0, n).Format("2006-01-02") }
	const driverID, otherID = "acc-driver-pg", "acc-other-pg"
	staff := domain.Actor{App: "acc-staff-pg", Role: "admin", CustomerID: "acc-staff-pg"}
	create := func(actor domain.Actor, customer string, offset int) domain.Reservation {
		t.Helper()
		in := application.Create{VehicleID: "auto-001", CustomerID: customer, StartsOn: day(offset), EndsOn: day(offset + 1), ExpectedTotalMinor: 5000000}
		res, err := svc.Create(ctx, actor, "admin-visible-"+customer+day(offset), in)
		if err != nil || res.Reservation == nil {
			t.Fatalf("create %s: %+v %v", customer, res, err)
		}
		return *res.Reservation
	}
	bySession := create(staff, driverID, 3)
	byOperator := create(domain.Actor{App: "operador", Role: "admin"}, driverID, 6)
	byService := create(domain.Actor{App: "car-cruds", Role: "service"}, driverID, 9)
	ownDriver := domain.Actor{App: driverID, Role: "client", CustomerID: driverID, AccountID: driverID, ClientApps: []string{"cliente-demo"}}
	own := create(ownDriver, driverID, 12)
	thirdParty := create(domain.Actor{App: "cliente-demo", Role: "client", CustomerID: driverID}, driverID, 15)
	otherDriver := create(staff, otherID, 18)

	page, err := svc.List(ctx, ownDriver, "", 1, 20)
	if err != nil || page.Total != 4 || len(page.Items) != 4 {
		t.Fatalf("Mis alquileres=%+v %v", page, err)
	}
	// Newest start first, as before.
	want := []string{own.ID, byService.ID, byOperator.ID, bySession.ID}
	for i, r := range page.Items {
		if r.ID != want[i] || r.CustomerID != driverID {
			t.Fatalf("orden o fila inesperada en %d: %+v", i, r)
		}
	}
	if p, err := svc.List(ctx, ownDriver, "", 2, 3); err != nil || p.Total != 4 || len(p.Items) != 1 || p.Items[0].ID != bySession.ID {
		t.Fatalf("paginado=%+v %v", p, err)
	}
	for _, r := range []domain.Reservation{bySession, byOperator, byService, own} {
		if got, err := svc.Get(ctx, ownDriver, r.ID); err != nil || got.ID != r.ID {
			t.Fatalf("consulta por código %s: %v", r.ID, err)
		}
	}
	for _, r := range []domain.Reservation{thirdParty, otherDriver} {
		if _, err := svc.Get(ctx, ownDriver, r.ID); err == nil || err.(*domain.Problem).Code != "NOT_FOUND" {
			t.Fatalf("fila ajena %s visible: %v", r.ID, err)
		}
	}
	other := domain.Actor{App: otherID, Role: "client", CustomerID: otherID, AccountID: otherID, ClientApps: []string{"cliente-demo"}}
	if p, err := svc.List(ctx, other, "", 1, 20); err != nil || p.Total != 1 || p.Items[0].ID != otherDriver.ID {
		t.Fatalf("otro conductor=%+v %v", p, err)
	}
	if _, err := svc.Get(ctx, other, bySession.ID); err == nil {
		t.Fatal("otro conductor leyó la reserva administrativa")
	}
	if _, err := svc.List(ctx, other, driverID, 1, 20); err == nil || err.(*domain.Problem).Code != "FORBIDDEN" {
		t.Fatalf("otro conductor amplió el alcance: %v", err)
	}
	// Third-party isolation and the administrative view keep their results.
	if p, err := svc.List(ctx, domain.Actor{App: "cliente-demo", Role: "client", CustomerID: driverID}, "", 1, 20); err != nil || p.Total != 1 || p.Items[0].ID != thirdParty.ID {
		t.Fatalf("aplicación tercera=%+v %v", p, err)
	}
	if p, err := svc.List(ctx, staff, driverID, 1, 20); err != nil || p.Total != 5 {
		t.Fatalf("vista administrativa=%+v %v", p, err)
	}
	// An empty exclusion list must exclude nothing (never NULL in SQL).
	repo := &Repository{Pool: pool, NewID: platform.UUID}
	if items, total, err := repo.List(ctx, domain.Scope{CustomerID: driverID}, 1, 50); err != nil || total != 5 || len(items) != 5 {
		t.Fatalf("exclusión vacía=%d %v", total, err)
	}
	if items, total, err := repo.List(ctx, domain.Scope{CustomerID: driverID, ExceptApps: []string{"cliente-demo", "operador"}}, 1, 50); err != nil || total != 3 || len(items) != 3 {
		t.Fatalf("exclusión múltiple=%d %v", total, err)
	}
	// The stored rows were not rewritten: OwnerApp keeps who created each one.
	for _, r := range []domain.Reservation{bySession, byOperator, byService, thirdParty} {
		stored, err := repo.Get(ctx, r.ID)
		if err != nil || stored.OwnerApp != r.OwnerApp {
			t.Fatalf("owner_app modificado %s: %+v %v", r.ID, stored, err)
		}
	}
}
