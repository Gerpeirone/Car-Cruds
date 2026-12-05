package data

import (
	"context"
	"errors"
	"time"

	"github.com/Gerpeirone/Car-Cruds/services/customers/business"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func (r *Repository) InsertAccount(ctx context.Context, a business.Account, hash string) error {
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	_, err = tx.Exec(ctx, `INSERT INTO customer_accounts (id, first_name, last_name, email, password_hash,dni,phone)
		VALUES ($1,$2,$3,$4,$5,$6,$7)`, a.ID, a.FirstName, a.LastName, a.Email, hash, a.DNI, a.Phone)
	var p *pgconn.PgError
	if errors.As(err, &p) && p.Code == "23505" {
		switch p.ConstraintName {
		case "customer_accounts_email_key":
			return &business.FieldIssue{Field: "email", Message: "El correo ya está registrado.", Duplicate: true}
		case "customer_accounts_dni_key":
			return &business.FieldIssue{Field: "dni", Message: "El DNI ya está registrado.", Duplicate: true}
		}
	}
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO customers(id,name,active,license_valid_until) VALUES($1,$2,true,NULL)`, a.ID, a.FirstName+" "+a.LastName)
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (r *Repository) AccountByEmail(ctx context.Context, email string) (business.Account, string, error) {
	var a business.Account
	var hash string
	err := r.Pool.QueryRow(ctx, `SELECT id::text, first_name, last_name, email, role, COALESCE(dni,''), COALESCE(phone,''), password_hash
		FROM customer_accounts WHERE email=$1`, email).Scan(&a.ID, &a.FirstName, &a.LastName, &a.Email, &a.Role, &a.DNI, &a.Phone, &hash)
	if errors.Is(err, pgx.ErrNoRows) {
		err = business.ErrAccountAuth
	}
	return a, hash, err
}

func (r *Repository) InsertSession(ctx context.Context, id string, tokenHash []byte, expires time.Time) error {
	_, err := r.Pool.Exec(ctx, `WITH expired AS (
		SELECT token_hash FROM customer_sessions WHERE expires_at <= now()
		ORDER BY expires_at LIMIT 100 FOR UPDATE SKIP LOCKED
	), removed AS (
		DELETE FROM customer_sessions s USING expired WHERE s.token_hash=expired.token_hash
	)
	INSERT INTO customer_sessions (token_hash, account_id, expires_at) VALUES ($1,$2,$3)`, tokenHash, id, expires)
	return err
}

func (r *Repository) AccountByID(ctx context.Context, id string) (business.Account, error) {
	var a business.Account
	err := r.Pool.QueryRow(ctx, `SELECT id::text,first_name,last_name,email,role,COALESCE(dni,''),COALESCE(phone,'') FROM customer_accounts WHERE id=$1`, id).Scan(&a.ID, &a.FirstName, &a.LastName, &a.Email, &a.Role, &a.DNI, &a.Phone)
	if errors.Is(err, pgx.ErrNoRows) {
		err = business.ErrAccountAuth
	}
	return a, err
}

func (r *Repository) RotateSession(ctx context.Context, old, next []byte) (business.Account, time.Time, error) {
	var a business.Account
	var expiry time.Time
	err := r.Pool.QueryRow(ctx, `UPDATE customer_sessions s SET token_hash=$2 FROM customer_accounts a
 WHERE s.token_hash=$1 AND s.expires_at>now() AND a.id=s.account_id
 RETURNING a.id::text,a.first_name,a.last_name,a.email,a.role,COALESCE(a.dni,''),COALESCE(a.phone,''),s.expires_at`, old, next).Scan(&a.ID, &a.FirstName, &a.LastName, &a.Email, &a.Role, &a.DNI, &a.Phone, &expiry)
	if errors.Is(err, pgx.ErrNoRows) {
		err = business.ErrAccountAuth
	}
	return a, expiry, err
}

func (r *Repository) DeleteSession(ctx context.Context, tokenHash []byte) error {
	_, err := r.Pool.Exec(ctx, "DELETE FROM customer_sessions WHERE token_hash=$1", tokenHash)
	return err
}
