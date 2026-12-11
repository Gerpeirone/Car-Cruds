package data

import (
	"context"
	"fmt"
	"github.com/Gerpeirone/Car-Cruds/internal/platform"
	"github.com/Gerpeirone/Car-Cruds/services/customers/business"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"os"
	"slices"
	"strings"
	"testing"
)

func isolatedCustomers(t *testing.T) (*pgxpool.Pool, *pgxpool.Config) {
	t.Helper()
	connection := os.Getenv("TEST_CUSTOMERS_DATABASE_URL")
	if connection == "" {
		connection = os.Getenv("TEST_DATABASE_URL")
	}
	if connection == "" {
		t.Skip("TEST_CUSTOMERS_DATABASE_URL o TEST_DATABASE_URL requiere PostgreSQL real")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, connection)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)
	if err = admin.Ping(ctx); err != nil {
		t.Fatal("PostgreSQL real no disponible")
	}
	schema := "test_customers_" + strings.ReplaceAll(platform.UUID(), "-", "")
	quoted := pgx.Identifier{schema}.Sanitize()
	if _, err = admin.Exec(ctx, "CREATE SCHEMA "+quoted); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec(ctx, "DROP SCHEMA "+quoted+" CASCADE"); err != nil {
			t.Error("No se pudo limpiar el esquema de prueba")
		}
	})
	config, err := pgxpool.ParseConfig(connection)
	if err != nil {
		t.Fatal(err)
	}
	config.ConnConfig.RuntimeParams["search_path"] = schema + ",public"
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err = Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	return pool, config
}

func TestRealPostgresCustomerPersistenceAndInbox(t *testing.T) {
	pool, _ := isolatedCustomers(t)
	ctx := context.Background()
	var err error
	if err = Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if err = SeedDemo(ctx, pool); err != nil {
		t.Fatal(err)
	}
	r := &Repository{Pool: pool}
	if _, err = r.Get(ctx, "cli-missing"); err == nil {
		t.Fatal("missing customer found")
	}
	c, err := r.Get(ctx, "cli-001")
	if err != nil || !c.Active {
		t.Fatal(c, err)
	}
	if err = r.Create(ctx, business.Customer{ID: "cli-extra", Name: "Persistido", Active: true}); err != nil {
		t.Fatal(err)
	}
	r = &Repository{Pool: pool}
	if c, err = r.Get(ctx, "cli-extra"); err != nil || c.Name != "Persistido" {
		t.Fatal(c, err)
	}
	for i := 0; i < 2; i++ {
		if err = r.RecordRental(ctx, "event-001", "res-001", "cli-001", []byte(`{"type":"RentalCompleted.v1"}`)); err != nil {
			t.Fatal(err)
		}
	}
	var history, inbox int
	pool.QueryRow(ctx, "SELECT count(*) FROM customer_rental_history").Scan(&history)
	pool.QueryRow(ctx, "SELECT count(*) FROM customer_inbox").Scan(&inbox)
	if history != 1 || inbox != 1 {
		t.Fatal("duplicate event effects", history, inbox)
	}
}

func TestProfileVersionAndAccountRolePersistence(t *testing.T) {
	pool, _ := isolatedCustomers(t)
	repo := &Repository{Pool: pool}
	ctx := context.Background()
	if err := repo.Create(ctx, business.Customer{ID: "driver", Name: "Conductor", Active: true}); err != nil {
		t.Fatal(err)
	}
	c, err := repo.Get(ctx, "driver")
	if err != nil {
		t.Fatal(err)
	}
	old := c
	c.Active = false
	updated, err := repo.Update(ctx, c)
	if err != nil || updated.Version != c.Version+1 {
		t.Fatal(updated, err)
	}
	if _, err = repo.Update(ctx, old); err == nil {
		t.Fatal("stale profile overwrote newer state")
	}
	stored, err := repo.Get(ctx, "driver")
	if err != nil || stored.Active {
		t.Fatal(stored, err)
	}
	id := platform.UUID()
	if err = repo.InsertAccount(ctx, business.Account{ID: id, FirstName: "Test", LastName: "Admin", Email: "admin@example.test", DNI: "12345678", Phone: "3511234567"}, "fixture-hash"); err != nil {
		t.Fatal(err)
	}
	if _, err = repo.ChangeRole(ctx, id, "client", "admin"); err != nil {
		t.Fatal(err)
	}
	if _, err = repo.ChangeRole(ctx, id, "admin", "client"); err == nil {
		t.Fatal("last admin removed")
	}
	if _, err = repo.ChangeRole(ctx, id, "employee", "client"); err == nil {
		t.Fatal("stale role accepted")
	}
}

func TestRetiredFieldPreservesHistoryAndDoesNotAffectProfileUpdates(t *testing.T) {
	pool, _ := isolatedCustomers(t)
	ctx := context.Background()
	if _, err := pool.Exec(ctx, "INSERT INTO customers(id,name,active,license_valid_until) VALUES('historical','Histórico',true,'2000-01-01')"); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := Migrate(ctx, pool); err != nil {
			t.Fatal(err)
		}
	}
	repo := &Repository{Pool: pool}
	profile, err := repo.Get(ctx, "historical")
	if err != nil || !profile.Active {
		t.Fatal(profile, err)
	}
	profile.Name, profile.Active = "Actualizado", false
	if _, err = repo.Update(ctx, profile); err != nil {
		t.Fatal(err)
	}
	var historicalDate string
	if err = pool.QueryRow(ctx, "SELECT license_valid_until::text FROM customers WHERE id='historical'").Scan(&historicalDate); err != nil || historicalDate != "2000-01-01" {
		t.Fatal(historicalDate, err)
	}
	if err = repo.Create(ctx, business.Customer{ID: "new-profile", Name: "Nuevo", Active: true}); err != nil {
		t.Fatal(err)
	}
	var empty bool
	if err = pool.QueryRow(ctx, "SELECT license_valid_until IS NULL FROM customers WHERE id='new-profile'").Scan(&empty); err != nil || !empty {
		t.Fatal(empty, err)
	}
}

// Regression: newly registered drivers have random UUID identifiers, so with
// 50 rows per page ordered by identifier they may fall outside the first page.
// The search by name or identifier and the active filter find them; LIKE
// wildcards in the search are literal.
func TestRealPostgresCustomerSearchFindsDriversBeyondFirstPage(t *testing.T) {
	pool, _ := isolatedCustomers(t)
	ctx := context.Background()
	r := &Repository{Pool: pool}
	for i := 0; i < 60; i++ {
		if err := r.Create(ctx, business.Customer{ID: fmt.Sprintf("0000-relleno-%02d", i), Name: fmt.Sprintf("Relleno %02d", i), Active: true}); err != nil {
			t.Fatal(err)
		}
	}
	newest := business.Customer{ID: "ffff6c1d-2e3f-4a5b-8c7d-registrado", Name: "Lucía Registrada", Active: true}
	inactive := business.Customer{ID: "ffff0000-inactivo", Name: "Lucía Inactiva", Active: false}
	literal := business.Customer{ID: "cli_100", Name: "Porcentaje 100% real", Active: true}
	for _, c := range []business.Customer{newest, inactive, literal} {
		if err := r.Create(ctx, c); err != nil {
			t.Fatal(err)
		}
	}
	ids := func(q business.CustomerQuery) []string {
		t.Helper()
		items, err := r.List(ctx, q)
		if err != nil {
			t.Fatal(err)
		}
		out := []string{}
		for _, c := range items {
			out = append(out, c.ID)
		}
		return out
	}
	if first := ids(business.CustomerQuery{Page: 1}); len(first) != 50 || slices.Contains(first, newest.ID) {
		t.Fatalf("la primera página debía reproducir el caso: %d filas", len(first))
	}
	if got := ids(business.CustomerQuery{Page: 1, Search: "lucía", ActiveOnly: true}); len(got) != 1 || got[0] != newest.ID {
		t.Fatalf("búsqueda por nombre de activos: %v", got)
	}
	if got := ids(business.CustomerQuery{Page: 1, Search: "LUCÍA"}); len(got) != 2 {
		t.Fatalf("búsqueda sin filtro de estado: %v", got)
	}
	if got := ids(business.CustomerQuery{Page: 1, Search: "ffff6c1d"}); len(got) != 1 || got[0] != newest.ID {
		t.Fatalf("búsqueda por identificador: %v", got)
	}
	if got := ids(business.CustomerQuery{Page: 1, Search: "100%"}); len(got) != 1 || got[0] != literal.ID {
		t.Fatalf("comodín %% no literal: %v", got)
	}
	if got := ids(business.CustomerQuery{Page: 1, Search: "cli_"}); len(got) != 1 || got[0] != literal.ID {
		t.Fatalf("comodín _ no literal: %v", got)
	}
	if got := ids(business.CustomerQuery{Page: 1, ActiveOnly: true, Search: "inactivo"}); len(got) != 0 {
		t.Fatalf("filtro de activos: %v", got)
	}
	if got := ids(business.CustomerQuery{Page: 2}); len(got) != 13 {
		t.Fatalf("segunda página: %d", len(got))
	}
}
