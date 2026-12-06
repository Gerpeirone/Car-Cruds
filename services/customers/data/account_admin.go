package data

import (
	"context"
	"errors"
	"github.com/Gerpeirone/Car-Cruds/services/customers/business"
	"github.com/jackc/pgx/v5"
)

func (r *Repository) ListAccounts(ctx context.Context, page int) ([]business.Account, error) {
	rows, err := r.Pool.Query(ctx, "SELECT id::text,first_name,last_name,email,role FROM customer_accounts ORDER BY email LIMIT 50 OFFSET $1", (page-1)*50)
	if err != nil {
		return nil, unavailable()
	}
	defer rows.Close()
	result := []business.Account{}
	for rows.Next() {
		var a business.Account
		if err = rows.Scan(&a.ID, &a.FirstName, &a.LastName, &a.Email, &a.Role); err != nil {
			return nil, unavailable()
		}
		result = append(result, a)
	}
	if rows.Err() != nil {
		return nil, unavailable()
	}
	return result, nil
}
func (r *Repository) ChangeRole(ctx context.Context, id, expected, role string) (business.Account, error) {
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return business.Account{}, unavailable()
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(1448201255)"); err != nil {
		return business.Account{}, unavailable()
	}
	var a business.Account
	err = tx.QueryRow(ctx, "SELECT id::text,first_name,last_name,email,role FROM customer_accounts WHERE id::text=$1 FOR UPDATE", id).Scan(&a.ID, &a.FirstName, &a.LastName, &a.Email, &a.Role)
	if errors.Is(err, pgx.ErrNoRows) {
		return a, &business.Problem{Code: "NOT_FOUND", Message: "Cuenta inexistente."}
	}
	if err != nil {
		return a, unavailable()
	}
	if a.Role != expected {
		return a, &business.Problem{Code: "VERSION_CONFLICT", Message: "El rol cambió. Volvé a consultar la cuenta."}
	}
	if a.Role == "admin" && role != "admin" {
		var count int
		if err = tx.QueryRow(ctx, "SELECT count(*) FROM customer_accounts WHERE role='admin'").Scan(&count); err != nil {
			return a, unavailable()
		}
		if count < 2 {
			return a, &business.Problem{Code: "CONFLICT", Message: "Debe conservarse al menos un administrador."}
		}
	}
	if _, err = tx.Exec(ctx, "UPDATE customer_accounts SET role=$2,updated_at=now() WHERE id::text=$1", id, role); err != nil {
		return a, unavailable()
	}
	if err = tx.Commit(ctx); err != nil {
		return a, unavailable()
	}
	a.Role = role
	return a, nil
}
