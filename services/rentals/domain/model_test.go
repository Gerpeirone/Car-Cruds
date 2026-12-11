package domain

import (
	"math"
	"testing"
	"time"
)

func TestCalendarPeriodAndExclusiveBoundary(t *testing.T) {
	now := time.Date(2026, 10, 16, 1, 0, 0, 0, time.UTC) // October 15 in Buenos Aires.
	p, err := NewPeriod("2026-10-15", "2026-10-18", now)
	if err != nil || p.Days != 3 {
		t.Fatalf("%+v %v", p, err)
	}
	adjacent, _ := NewPeriod("2026-10-18", "2026-10-19", now)
	if p.Overlaps(adjacent) {
		t.Fatal("exclusive boundary overlapped")
	}
	for _, dates := range [][2]string{{"2026-10-14", "2026-10-18"}, {"2026-10-15", "2026-10-15"}, {"2026-10-15", "2026-11-15"}, {"2026-02-30", "2026-03-01"}, {"2026-10-15T00:00:00Z", "2026-10-18"}} {
		if _, err := NewPeriod(dates[0], dates[1], now); err == nil {
			t.Fatal("invalid period accepted", dates)
		}
	}
}
func TestQuoteOverflowAndStateTransitions(t *testing.T) {
	q := Quote{DailyRateMinor: 5000000, Currency: "ARS"}
	if value, err := q.Total(3); err != nil || value != 15000000 {
		t.Fatal(value, err)
	}
	q.DailyRateMinor = math.MaxInt64
	if _, err := q.Total(2); err == nil {
		t.Fatal("overflow accepted")
	}
	r := Reservation{Status: Reserved}
	v, p := r.Transition(Cancelled)
	if p != nil || v.Status != Cancelled {
		t.Fatal(v, p)
	}
	if _, p = v.Transition(Active); p == nil {
		t.Fatal("cancelled reactivated")
	}
	if _, p = v.Transition(Cancelled); p != nil {
		t.Fatal("cancel replay rejected")
	}
	r.Status = Active
	if _, p = r.Transition(Cancelled); p == nil {
		t.Fatal("active cancelled")
	}
}

func TestAccountRentalsAcrossRoles(t *testing.T) {
	for _, role := range []string{"client", "employee", "admin"} {
		t.Run(role, func(t *testing.T) {
			a := Actor{App: "account-one", CustomerID: "account-one", AccountID: "account-one", Role: role}
			if !a.CanCreate("account-one") || a.CanCreate("account-two") {
				t.Fatal("creation must belong to the account")
			}
			scope, p := a.ListScope("")
			if p != nil || scope.CustomerID != "account-one" || scope.OnlyApp != "" {
				t.Fatal("own list must be scoped to the account's driver")
			}
			own := Reservation{OwnerApp: "account-one", CustomerID: "account-one"}
			other := Reservation{OwnerApp: "account-two", CustomerID: "account-two"}
			if !a.CanRead(own) {
				t.Fatal("own read rejected")
			}
			if a.CanRead(other) {
				t.Fatal("foreign read allowed")
			}
			if role == "admin" && !(Actor{App: "operator", Role: "admin"}).CanRead(other) {
				t.Fatal("administrative read lost")
			}
		})
	}
	if (Actor{}).CanCreate("account-one") {
		t.Fatal("anonymous creation")
	}
}

func TestOperationalReservationPermissions(t *testing.T) {
	foreign := Reservation{OwnerApp: "other-app", CustomerID: "other-customer"}
	for _, role := range []string{"admin", "employee", "service"} {
		actor := Actor{App: "operator", Role: role}
		if !actor.CanRead(foreign) || !actor.CanCreate(foreign.CustomerID) {
			t.Fatalf("role %s lost operational permissions", role)
		}
		scope, problem := actor.ListScope(foreign.CustomerID)
		if problem != nil || scope.CustomerID != foreign.CustomerID || scope.OnlyApp != "" || len(scope.ExceptApps) != 0 {
			t.Fatalf("role %s cannot list a driver's reservations", role)
		}
		actor.AccountID = "operator"
		if actor.CanRead(foreign) || actor.CanCreate(foreign.CustomerID) {
			t.Fatalf("role %s escaped personal scope", role)
		}
	}
}

// Regression: a reservation an operator created for a driver (OwnerApp is the
// staff session, the "operador" credential or the internal service) must be
// visible from the driver's personal account, while reservations of other
// drivers and those a third-party client application created stay hidden.
func TestDriverAccountSeesReservationsCreatedOnItsBehalf(t *testing.T) {
	driver := Actor{App: "acc-driver", Role: "client", CustomerID: "acc-driver", AccountID: "acc-driver", ClientApps: []string{"cliente-demo"}}
	visible := []Reservation{
		{ID: "own", OwnerApp: "acc-driver", CustomerID: "acc-driver"},
		{ID: "staff-session", OwnerApp: "acc-staff", CustomerID: "acc-driver"},
		{ID: "operator-credential", OwnerApp: "operador", CustomerID: "acc-driver"},
		{ID: "internal-service", OwnerApp: "car-cruds", CustomerID: "acc-driver"},
	}
	hidden := []Reservation{
		{ID: "other-driver-by-staff", OwnerApp: "acc-staff", CustomerID: "acc-other"},
		{ID: "other-driver-own", OwnerApp: "acc-other", CustomerID: "acc-other"},
		{ID: "third-party-app", OwnerApp: "cliente-demo", CustomerID: "acc-driver"},
		{ID: "no-driver", OwnerApp: "acc-driver", CustomerID: ""},
	}
	scope, p := driver.ListScope("")
	if p != nil {
		t.Fatal(p)
	}
	if same, p := driver.ListScope("acc-driver"); p != nil || same.CustomerID != scope.CustomerID {
		t.Fatal("naming itself must keep the same scope", same, p)
	}
	for _, r := range visible {
		if !driver.CanRead(r) || !scope.Includes(r) {
			t.Fatalf("%s: read=%v list=%v", r.ID, driver.CanRead(r), scope.Includes(r))
		}
	}
	for _, r := range hidden {
		if driver.CanRead(r) || scope.Includes(r) {
			t.Fatalf("%s leaked: read=%v list=%v", r.ID, driver.CanRead(r), scope.Includes(r))
		}
	}
	if _, p := driver.ListScope("acc-other"); p == nil || p.Code != "FORBIDDEN" {
		t.Fatal("a driver must not widen its scope to another driver", p)
	}
	// Creating for another driver stays forbidden: visibility does not
	// widen what a personal account may do.
	if driver.CanCreate("acc-other") {
		t.Fatal("personal account created for another driver")
	}
}

// Application isolation is unchanged: a third-party client credential still
// reads only what it created, even for its own driver.
func TestThirdPartyClientApplicationStaysIsolated(t *testing.T) {
	app := Actor{App: "cliente-demo", Role: "client", CustomerID: "cli-001"}
	byOperator := Reservation{ID: "by-operator", OwnerApp: "operador", CustomerID: "cli-001"}
	own := Reservation{ID: "own", OwnerApp: "cliente-demo", CustomerID: "cli-001"}
	if app.CanRead(byOperator) || !app.CanRead(own) {
		t.Fatal("third-party application isolation changed")
	}
	scope, p := app.ListScope("")
	if p != nil || scope.Includes(byOperator) || !scope.Includes(own) || scope.OnlyApp != "cliente-demo" {
		t.Fatal("third-party list isolation changed", scope, p)
	}
	if (Actor{Role: "client"}).CanRead(Reservation{}) {
		t.Fatal("empty client identity read an empty reservation")
	}
}

// A staff member's own account (/v1/me) is a personal scope too: it sees the
// reservations of its own driver identity, never another driver's, even when
// it created them for that driver from the operator panel.
func TestStaffPersonalScopeDoesNotSeeDriversItServed(t *testing.T) {
	staff := Actor{App: "acc-staff", Role: "admin", CustomerID: "acc-staff", AccountID: "acc-staff", ClientApps: []string{"cliente-demo"}}
	served := Reservation{OwnerApp: "acc-staff", CustomerID: "acc-driver"}
	if staff.CanRead(served) {
		t.Fatal("personal scope read another driver's reservation")
	}
	if scope, _ := staff.ListScope(""); scope.Includes(served) {
		t.Fatal("personal list included another driver's reservation")
	}
	staff.AccountID = ""
	if !staff.CanRead(served) {
		t.Fatal("administrative read lost")
	}
}
