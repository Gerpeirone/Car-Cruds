// Package domain contains rental rules without transport or persistence types.
package domain

import (
	"fmt"
	"regexp"
	"slices"
	"time"
	_ "time/tzdata"
)

type Status string

const (
	Reserved  Status = "RESERVED"
	Active    Status = "ACTIVE"
	Completed Status = "COMPLETED"
	Cancelled Status = "CANCELLED"
)

type Problem struct{ Code, Message string }

func (p *Problem) Error() string         { return p.Code + ": " + p.Message }
func Fail(code, message string) *Problem { return &Problem{Code: code, Message: message} }

type Period struct {
	StartsOn, EndsOn string
	Days             int
}

var Identifier = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`)
var Branch, _ = time.LoadLocation("America/Buenos_Aires")

func NewPeriod(start, end string, now time.Time) (Period, *Problem) {
	s, e := parseDate(start), parseDate(end)
	if s.IsZero() || e.IsZero() {
		return Period{}, Fail("INVALID_INPUT", "Fechas válidas YYYY-MM-DD requeridas.")
	}
	today := now.In(Branch).Format("2006-01-02")
	if start < today {
		return Period{}, Fail("INVALID_INPUT", "El inicio no puede ser anterior al día actual de la sucursal.")
	}
	days := int(e.Sub(s) / (24 * time.Hour))
	if days < 1 || days > 30 {
		return Period{}, Fail("INVALID_INPUT", "El período [inicio, fin) debe durar entre 1 y 30 días.")
	}
	return Period{start, end, days}, nil
}

func parseDate(value string) time.Time {
	d, err := time.Parse("2006-01-02", value)
	if err != nil || d.Format("2006-01-02") != value {
		return time.Time{}
	}
	return d
}

func (p Period) Overlaps(other Period) bool {
	return p.StartsOn < other.EndsOn && other.StartsOn < p.EndsOn
}

type Customer struct {
	ID     string
	Active bool
}

type Quote struct {
	VehicleID      string
	Active         bool
	DailyRateMinor int64
	Currency       string
}

func (q Quote) Total(days int) (int64, *Problem) {
	if q.Currency != "ARS" || q.DailyRateMinor <= 0 || days < 1 || days > 30 || q.DailyRateMinor > (int64(1<<63-1)/int64(days)) {
		return 0, Fail("DEPENDENCY_UNAVAILABLE", "La tarifa autoritativa no es válida.")
	}
	return q.DailyRateMinor * int64(days), nil
}

type Reservation struct {
	ID, OwnerApp, VehicleID, CustomerID string
	Status                              Status
	Period                              Period
	DailyRateMinor, TotalMinor          int64
	Currency                            string
}

// Actor is the validated caller. AccountID scopes personal operations to the
// authenticated account. ClientApps names the third-party applications whose
// static credential acts as one driver: their reservations stay isolated to
// them, so a personal account does not see them.
type Actor struct {
	App, Role, CustomerID, AccountID string
	ClientApps                       []string
}

func (a Actor) canManageReservations() bool {
	return a.AccountID == "" && (a.Role == "admin" || a.Role == "employee" || a.Role == "service")
}

// Scope selects one driver's reservations. OnlyApp, when set, keeps those
// created by that application; ExceptApps drops those created by any of them.
type Scope struct {
	CustomerID string
	OnlyApp    string
	ExceptApps []string
}

// Includes applies the same filter the repository applies in SQL.
func (s Scope) Includes(r Reservation) bool {
	return s.CustomerID != "" && r.CustomerID == s.CustomerID &&
		(s.OnlyApp == "" || r.OwnerApp == s.OnlyApp) && !slices.Contains(s.ExceptApps, r.OwnerApp)
}

// accountScope covers a personal account: the driver is the account itself,
// and the reservation was created by the account or, on its behalf, by the
// rental company (staff session, operator or service credential). Reservations
// a third-party client application created for that driver remain isolated.
func (a Actor) accountScope() Scope {
	except := make([]string, 0, len(a.ClientApps))
	for _, app := range a.ClientApps {
		if app != a.AccountID {
			except = append(except, app)
		}
	}
	return Scope{CustomerID: a.AccountID, ExceptApps: except}
}

func (a Actor) CanRead(r Reservation) bool {
	if a.AccountID != "" {
		return a.accountScope().Includes(r)
	}
	if a.canManageReservations() {
		return true
	}
	return a.Role == "client" && a.App != "" && a.CustomerID != "" && a.App == r.OwnerApp && a.CustomerID == r.CustomerID
}

// ListScope returns which driver's reservations the actor may list, with the
// same rule CanRead applies to one reservation. A client always gets its own
// driver, derived from the validated credential; a requested customerID that
// differs is refused instead of silently widened. A third-party client
// application only lists what it created itself.
func (a Actor) ListScope(requested string) (Scope, *Problem) {
	if a.AccountID != "" {
		if requested != "" && requested != a.AccountID {
			return Scope{}, Fail("FORBIDDEN", "Solo podés consultar tus propias reservas.")
		}
		return a.accountScope(), nil
	}
	switch {
	case a.Role == "client" && a.CustomerID != "" && a.App != "":
		if requested != "" && requested != a.CustomerID {
			return Scope{}, Fail("FORBIDDEN", "Solo podés consultar tus propias reservas.")
		}
		return Scope{CustomerID: a.CustomerID, OnlyApp: a.App}, nil
	case a.canManageReservations() && a.App != "":
		if !Identifier.MatchString(requested) {
			return Scope{}, Fail("INVALID_INPUT", "customerId es obligatorio para consultar reservas de un conductor.")
		}
		return Scope{CustomerID: requested}, nil
	default:
		return Scope{}, Fail("FORBIDDEN", "La aplicación no tiene permiso para esta operación.")
	}
}
func (a Actor) CanCreate(customerID string) bool {
	if a.AccountID != "" {
		return a.App == a.AccountID && customerID == a.AccountID
	}
	return a.App != "" && (a.canManageReservations() || (a.Role == "client" && a.CustomerID == customerID))
}

func (r Reservation) Transition(next Status) (Reservation, *Problem) {
	if r.Status == next {
		return r, nil
	}
	valid := (r.Status == Reserved && (next == Cancelled || next == Active)) || (r.Status == Active && next == Completed)
	if !valid {
		return r, Fail("INVALID_STATE", fmt.Sprintf("No se permite %s → %s.", r.Status, next))
	}
	r.Status = next
	return r, nil
}

type Maintenance struct {
	ID        string `json:"id"`
	VehicleID string `json:"vehicleId"`
	StartsOn  string `json:"startsOn"`
	EndsOn    string `json:"endsOn"`
}
