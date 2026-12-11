package data

import (
	"context"
	_ "embed"
	"errors"
	"github.com/Gerpeirone/Car-Cruds/services/customers/business"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"strings"
)

//go:embed migrations/001.sql
var migration string

//go:embed migrations/002_accounts.sql
var accountMigration string

//go:embed migrations/003_identity.sql
var identityMigration string

//go:embed migrations/004_account_rentals.sql
var accountRentalsMigration string

//go:embed migrations/005_profile_version.sql
var profileVersionMigration string

//go:embed migrations/006_retire_driving_license.sql
var retireDrivingLicenseMigration string

func Migrate(ctx context.Context, pool *pgxpool.Pool) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(1448201254)"); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, migration); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, accountMigration); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, identityMigration); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, accountRentalsMigration); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, profileVersionMigration); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, retireDrivingLicenseMigration); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
func SeedDemo(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Exec(ctx, "INSERT INTO customers(id,name,active) VALUES ('cli-001','Cliente demo',true),('cli-blocked','Cliente bloqueado',false) ON CONFLICT(id) DO NOTHING")
	return err
}

type Repository struct{ Pool *pgxpool.Pool }

func unavailable() *business.Problem {
	return &business.Problem{Code: "DEPENDENCY_UNAVAILABLE", Message: "El almacenamiento no está disponible."}
}
func (r *Repository) Get(ctx context.Context, id string) (business.Customer, error) {
	var c business.Customer
	err := r.Pool.QueryRow(ctx, "SELECT c.id,c.name,c.active,c.version FROM customers c WHERE c.id=$1", id).Scan(&c.ID, &c.Name, &c.Active, &c.Version)
	if errors.Is(err, pgx.ErrNoRows) {
		return c, &business.Problem{Code: "NOT_FOUND", Message: "Cliente inexistente."}
	}
	if err != nil {
		return c, unavailable()
	}
	return c, nil
}

// likeEscaper makes the search text literal inside an ILIKE pattern.
var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

func (r *Repository) List(ctx context.Context, q business.CustomerQuery) ([]business.Customer, error) {
	pattern := "%" + likeEscaper.Replace(q.Search) + "%"
	rows, err := r.Pool.Query(ctx, `SELECT id,name,active,version FROM customers
		WHERE ($1 = '' OR id ILIKE $2 OR name ILIKE $2) AND (NOT $3 OR active)
		ORDER BY id LIMIT 50 OFFSET $4`, q.Search, pattern, q.ActiveOnly, (q.Page-1)*50)
	if err != nil {
		return nil, unavailable()
	}
	defer rows.Close()
	result := []business.Customer{}
	for rows.Next() {
		var c business.Customer
		if err = rows.Scan(&c.ID, &c.Name, &c.Active, &c.Version); err != nil {
			return nil, unavailable()
		}
		result = append(result, c)
	}
	if rows.Err() != nil {
		return nil, unavailable()
	}
	return result, nil
}
func (r *Repository) Create(ctx context.Context, c business.Customer) error {
	_, err := r.Pool.Exec(ctx, "INSERT INTO customers(id,name,active) VALUES($1,$2,$3)", c.ID, c.Name, c.Active)
	if err != nil {
		var p *pgconn.PgError
		if errors.As(err, &p) && p.Code == "23505" {
			return &business.Problem{Code: "CONFLICT", Message: "El identificador de cliente ya existe."}
		}
		return unavailable()
	}
	return nil
}
func (r *Repository) RecordRental(ctx context.Context, eventID, reservationID, customerID string, payload []byte) error {
	_, err := r.ApplyRental(ctx, RentalCompleted{EventID: eventID, Type: "RentalCompleted.v1", ReservationID: reservationID, CustomerID: customerID}, payload)
	return err
}

// ApplyRental registers the eventId in the inbox and the history in one
// transaction. A repeated eventId, or another event for the same reservation,
// leaves a single history entry; applied reports whether this call wrote it.
func (r *Repository) ApplyRental(ctx context.Context, e RentalCompleted, payload []byte) (bool, error) {
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)
	result, err := tx.Exec(ctx, "INSERT INTO customer_inbox(event_id) VALUES($1) ON CONFLICT DO NOTHING", e.EventID)
	if err != nil {
		return false, err
	}
	if result.RowsAffected() == 0 {
		return false, tx.Commit(ctx)
	}
	result, err = tx.Exec(ctx, "INSERT INTO customer_rental_history(event_id,reservation_id,customer_id,payload) VALUES($1,$2,$3,$4) ON CONFLICT(reservation_id) DO NOTHING", e.EventID, e.ReservationID, e.CustomerID, payload)
	if err != nil {
		return false, err
	}
	return result.RowsAffected() == 1, tx.Commit(ctx)
}

func (r *Repository) Update(ctx context.Context, c business.Customer) (business.Customer, error) {
	err := r.Pool.QueryRow(ctx, "UPDATE customers SET name=$2,active=$3,version=version+1 WHERE id=$1 AND version=$4 RETURNING version", c.ID, c.Name, c.Active, c.Version).Scan(&c.Version)
	if errors.Is(err, pgx.ErrNoRows) {
		return c, &business.Problem{Code: "VERSION_CONFLICT", Message: "El perfil cambió o ya no existe. Volvé a consultarlo."}
	}
	if err != nil {
		return c, unavailable()
	}
	return c, nil
}
