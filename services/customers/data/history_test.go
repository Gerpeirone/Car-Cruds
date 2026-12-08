package data

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestParseRetryDelays(t *testing.T) {
	got, err := ParseRetryDelays("")
	if err != nil || len(got) != len(DefaultHistoryRetryDelays) || got[0] != 5*time.Second {
		t.Fatalf("default policy: %v %v", got, err)
	}
	got[0] = time.Hour
	if DefaultHistoryRetryDelays[0] != 5*time.Second {
		t.Fatal("the default policy must not be shared")
	}
	got, err = ParseRetryDelays(" 2s, 1m30s ")
	if err != nil || len(got) != 2 || got[1] != 90*time.Second {
		t.Fatalf("custom policy: %v %v", got, err)
	}
	for _, bad := range []string{"0s", "500ms", "2h", "abc", "1s,,2s", "1s,1s,1s,1s,1s,1s,1s,1s,1s,1s,1s", "1500us"} {
		if _, err := ParseRetryDelays(bad); err == nil {
			t.Errorf("%q must be rejected", bad)
		}
	}
}

func TestParseRentalCompleted(t *testing.T) {
	valid := `{"eventId":"e1","type":"RentalCompleted.v1","reservationId":"r1","customerId":"c1","extra":true}`
	if e, err := ParseRentalCompleted([]byte(valid)); err != nil || e.EventID != "e1" || e.ReservationID != "r1" {
		t.Fatalf("valid event rejected: %+v %v", e, err)
	}
	for _, body := range []string{``, `{`, `[]`, `{"eventId":"e1","type":"RentalCancelled.v1","reservationId":"r1","customerId":"c1"}`, `{"type":"RentalCompleted.v1","reservationId":"r1","customerId":"c1"}`, `{"eventId":"e1","type":"RentalCompleted.v1","customerId":"c1"}`, `{"eventId":"e1","type":"RentalCompleted.v1","reservationId":"r1"}`} {
		if _, err := ParseRentalCompleted([]byte(body)); !errors.Is(err, ErrInvalidContract) {
			t.Errorf("%q must be invalid", body)
		}
	}
}

func TestClassifyStorageError(t *testing.T) {
	cases := []struct {
		err       error
		permanent bool
		code      string
	}{
		{&pgconn.PgError{Code: "23503"}, true, "23503"},
		{&pgconn.PgError{Code: "22P02"}, true, "22P02"},
		{&pgconn.PgError{Code: "57P01"}, false, "57P01"},
		{&pgconn.PgError{Code: "55P03"}, false, "55P03"},
		{&pgconn.PgError{Code: "40P01"}, false, "40P01"},
		{&pgconn.PgError{Code: "3D000"}, false, "3D000"},
		{&pgconn.PgError{Code: "42501"}, false, "42501"},
		{&pgconn.PgError{Code: "x"}, false, "unavailable"},
		{fmt.Errorf("wrapped: %w", &pgconn.PgError{Code: "23502"}), true, "23502"},
		{context.DeadlineExceeded, false, "timeout"},
		{errors.New("dial tcp: connection refused"), false, "unavailable"},
	}
	for _, c := range cases {
		permanent, code := ClassifyStorageError(c.err)
		if permanent != c.permanent || code != c.code {
			t.Errorf("%v: got %v/%s, want %v/%s", c.err, permanent, code, c.permanent, c.code)
		}
	}
}

func TestDecideHistoryPolicy(t *testing.T) {
	delays := []time.Duration{2 * time.Second, 4 * time.Second}
	transient := errors.New("connection refused")
	steps := []struct {
		attempts int
		err      error
		action   historyAction
		delay    time.Duration
		reason   string
	}{
		{0, nil, actionAck, 0, ""},
		{0, transient, actionRetry, 2 * time.Second, ""},
		{1, transient, actionRetry, 4 * time.Second, ""},
		{2, transient, actionDeadLetter, 0, ReasonRetriesExhausted},
		{9, transient, actionDeadLetter, 0, ReasonRetriesExhausted},
		{0, ErrInvalidContract, actionDeadLetter, 0, ReasonInvalidContract},
		{0, &pgconn.PgError{Code: "23503"}, actionDeadLetter, 0, ReasonPermanentStorage},
		{1, nil, actionAck, 0, ""},
	}
	for _, s := range steps {
		action, delay, reason, _ := decideHistory(s.attempts, s.err, delays)
		if action != s.action || delay != s.delay || reason != s.reason {
			t.Errorf("attempts=%d err=%v: got %v/%s/%q", s.attempts, s.err, action, delay, reason)
		}
	}
	if action, _, reason, _ := decideHistory(0, transient, nil); action != actionDeadLetter || reason != ReasonRetriesExhausted {
		t.Error("without delays a transient failure must go to the failed queue")
	}
}

func TestAttemptsFromHeaders(t *testing.T) {
	for _, c := range []struct {
		value any
		want  int
	}{{nil, 0}, {int32(3), 3}, {int64(4), 4}, {5, 5}, {"6", 6}, {"x", 0}, {int32(-2), 0}, {1.5, 0}} {
		if got := AttemptsFromHeaders(map[string]any{HeaderAttempts: c.value}); got != c.want {
			t.Errorf("%v: got %d want %d", c.value, got, c.want)
		}
	}
}

func TestRetryQueueNameIncludesDelay(t *testing.T) {
	topology := DefaultHistoryTopology()
	if got := topology.RetryQueue(90 * time.Second); got != "customers.rental-history.retry.90000ms" {
		t.Fatal(got)
	}
}
