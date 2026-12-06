package data

import (
	"context"
	"github.com/Gerpeirone/Car-Cruds/internal/platform"
	"github.com/Gerpeirone/Car-Cruds/services/customers/business"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"os"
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
