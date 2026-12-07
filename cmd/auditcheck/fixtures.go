package main

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"net"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
)

type vehicle struct {
	Plate          string `json:"plate"`
	Year           int    `json:"year"`
	ID             string `json:"vehicleId"`
	Brand          string `json:"brand"`
	Model          string `json:"model"`
	Category       string `json:"category"`
	Transmission   string `json:"transmission"`
	Seats          int    `json:"seats"`
	DailyRateMinor int64  `json:"dailyRateMinor"`
	Currency       string `json:"currency"`
	Active         bool   `json:"active"`
	Version        int64  `json:"version,omitempty"`
}

type reservation struct {
	ID, Status, VehicleID, CustomerID, StartsOn, EndsOn string
	TotalMinor                                          int64
}

const rate = 1000000

var vehicleMu sync.Mutex
var vehicleSeq int

func randomLetters(n int) string {
	const letters = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	var b strings.Builder
	for i := 0; i < n; i++ {
		v, _ := rand.Int(rand.Reader, big.NewInt(26))
		b.WriteByte(letters[v.Int64()])
	}
	return b.String()
}

func randomDigits(n int) string {
	v, _ := rand.Int(rand.Reader, big.NewInt(int64(pow10(n))))
	return fmt.Sprintf("%0*d", n, v.Int64())
}

func pow10(n int) int {
	r := 1
	for i := 0; i < n; i++ {
		r *= 10
	}
	return r
}

// newVehicle crea un vehículo propio de esta ejecución y registra su baja lógica.
func (a *audit) newVehicle(ctx context.Context, brand string) (vehicle, error) {
	vehicleMu.Lock()
	vehicleSeq++
	id := fmt.Sprintf("audit-%s-v%d", a.run, vehicleSeq)
	vehicleMu.Unlock()
	v := vehicle{Plate: randomLetters(2) + randomDigits(3) + randomLetters(2), Year: 2024, ID: id, Brand: brand, Model: "Auditoria" + a.run, Category: "sedan", Transmission: "manual", Seats: 5, DailyRateMinor: rate, Currency: "ARS", Active: true}
	for attempt := 0; attempt < 3; attempt++ {
		r := a.do(ctx, "POST", "/v1/vehicles", bearer(a.admin), v, "")
		if r.Status == 409 {
			v.Plate = randomLetters(2) + randomDigits(3) + randomLetters(2)
			continue
		}
		if r.Status != 201 {
			return v, fmt.Errorf("alta de vehículo: %s", r.summary())
		}
		var stored vehicle
		if err := r.decode(&stored); err != nil {
			return v, err
		}
		a.cleanup = append(a.cleanup, func(ctx context.Context) error { return a.deactivateVehicle(ctx, id) })
		return stored, nil
	}
	return v, errors.New("alta de vehículo: patente repetida")
}

func (a *audit) deactivateVehicle(ctx context.Context, id string) error {
	for attempt := 0; attempt < 3; attempt++ {
		r := a.do(ctx, "GET", "/v1/vehicles/"+id+"/quote", bearer(a.admin), nil, "")
		if r.Status == 404 {
			return nil
		}
		var q struct {
			Version int64 `json:"version"`
		}
		if r.Status != 200 || r.decode(&q) != nil {
			return fmt.Errorf("versión de %s: %s", id, r.summary())
		}
		r = a.do(ctx, "GET", "/v1/vehicles/"+id, bearer(a.admin), nil, "")
		var v vehicle
		if r.Status != 200 || r.decode(&v) != nil {
			return fmt.Errorf("ficha de %s: %s", id, r.summary())
		}
		if !v.Active && v.Version == q.Version {
			return nil
		}
		v.Active, v.Version = false, q.Version
		r = a.do(ctx, "PUT", "/v1/vehicles/"+id, bearer(a.admin), v, "")
		if r.Status == 200 {
			return nil
		}
		if r.Status != 409 {
			return fmt.Errorf("baja de %s: %s", id, r.summary())
		}
	}
	return fmt.Errorf("baja de %s: conflicto persistente", id)
}

// release cancela o devuelve las reservas que quedaron abiertas.
func (a *audit) release(id string) func(context.Context) error {
	return func(ctx context.Context) error {
		r := a.do(ctx, "GET", "/v1/reservations/"+id, bearer(a.admin), nil, "")
		var v reservation
		if r.Status != 200 || r.decode(&v) != nil {
			return fmt.Errorf("estado de %s: %s", id, r.summary())
		}
		switch v.Status {
		case "RESERVED":
			r = a.do(ctx, "DELETE", "/v1/reservations/"+id, bearer(a.admin), nil, "")
		case "ACTIVE":
			r = a.do(ctx, "POST", "/v1/reservations/"+id+"/return", bearer(a.admin), nil, "")
		default:
			return nil
		}
		if r.Status != 200 {
			return fmt.Errorf("liberación de %s: %s", id, r.summary())
		}
		return nil
	}
}

func (a *audit) booking(vehicleID string, start, days int) map[string]any {
	t := a.today()
	return map[string]any{"vehicleId": vehicleID, "startsOn": day(t, start), "endsOn": day(t, start+days), "expectedTotalMinor": int64(days) * rate}
}

// database abre una conexión PostgreSQL de loopback en modo sólo lectura.
func database(ctx context.Context, service string, readOnly bool) (*pgx.Conn, error) {
	value := os.Getenv("SMOKE_" + strings.ToUpper(service) + "_DATABASE_URL")
	if value == "" && postgresAddr != "" && os.Getenv(strings.ToUpper(service)+"_DB_PASSWORD") != "" {
		value = (&url.URL{Scheme: "postgres", User: url.UserPassword(service, os.Getenv(strings.ToUpper(service)+"_DB_PASSWORD")), Host: postgresAddr, Path: "/" + service, RawQuery: "sslmode=disable"}).String()
	}
	u, err := url.Parse(value)
	if value == "" || err != nil {
		return nil, fmt.Errorf("%w: falta URL local de %s", errSkip, service)
	}
	ip := net.ParseIP(u.Hostname())
	if u.Hostname() != "localhost" && (ip == nil || !ip.IsLoopback()) {
		return nil, errors.New("sólo se admite PostgreSQL de loopback")
	}
	cfg, err := pgx.ParseConfig(value)
	if err != nil {
		return nil, errors.New("URL PostgreSQL inválida")
	}
	cfg.ConnectTimeout = 3 * time.Second
	if readOnly {
		cfg.RuntimeParams["default_transaction_read_only"] = "on"
	}
	conn, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("PostgreSQL %s no disponible", service)
	}
	return conn, nil
}

func count(ctx context.Context, conn *pgx.Conn, query string, args ...any) (int, error) {
	var n int
	err := conn.QueryRow(ctx, query, args...).Scan(&n)
	return n, err
}
