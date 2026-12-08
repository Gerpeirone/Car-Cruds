package data

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/prometheus/client_golang/prometheus"
)

// RentalCompleted is the part of RentalCompleted.v1 that Clientes needs to
// record history. The full body is stored as received.
type RentalCompleted struct {
	EventID       string `json:"eventId"`
	Type          string `json:"type"`
	ReservationID string `json:"reservationId"`
	CustomerID    string `json:"customerId"`
}

// ErrInvalidContract marks a message that can never be applied: retrying it
// cannot succeed, so it goes straight to the failed queue.
var ErrInvalidContract = errors.New("mensaje fuera del contrato RentalCompleted.v1")

func ParseRentalCompleted(body []byte) (RentalCompleted, error) {
	var e RentalCompleted
	if json.Unmarshal(body, &e) != nil || e.EventID == "" || e.Type != "RentalCompleted.v1" || e.ReservationID == "" || e.CustomerID == "" {
		return RentalCompleted{}, ErrInvalidContract
	}
	return e, nil
}

// Failure reasons recorded in x-carcruds-failure-reason and in metrics.
const (
	ReasonInvalidContract  = "invalid_contract"
	ReasonPermanentStorage = "permanent_storage"
	ReasonRetriesExhausted = "retries_exhausted"
)

// Headers written by the consumer and by cmd/historyreplay.
const (
	HeaderAttempts      = "x-carcruds-attempts"
	HeaderFailureReason = "x-carcruds-failure-reason"
	HeaderLastError     = "x-carcruds-last-error"
	HeaderFailedAt      = "x-carcruds-failed-at"
	HeaderReplays       = "x-carcruds-replays"
)

// DefaultHistoryRetryDelays waits 5 s, 15 s, 30 s, 1 min, 2 min and 5 min:
// seven attempts over about 9 minutes before the failed queue.
var DefaultHistoryRetryDelays = []time.Duration{5 * time.Second, 15 * time.Second, 30 * time.Second, time.Minute, 2 * time.Minute, 5 * time.Minute}

// ParseRetryDelays reads HISTORY_RETRY_DELAYS ("5s,15s,30s"). Empty means the
// default policy. Bounds keep retries deferred (never immediate) and finite.
func ParseRetryDelays(value string) ([]time.Duration, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return append([]time.Duration(nil), DefaultHistoryRetryDelays...), nil
	}
	parts := strings.Split(value, ",")
	if len(parts) > 10 {
		return nil, errors.New("HISTORY_RETRY_DELAYS admite como máximo 10 esperas")
	}
	delays := make([]time.Duration, 0, len(parts))
	for _, part := range parts {
		d, err := time.ParseDuration(strings.TrimSpace(part))
		if err != nil || d < time.Second || d > time.Hour || d%time.Millisecond != 0 {
			return nil, fmt.Errorf("HISTORY_RETRY_DELAYS: espera inválida %q (entre 1s y 1h)", strings.TrimSpace(part))
		}
		delays = append(delays, d)
	}
	return delays, nil
}

// ClassifyStorageError tells whether a failure belongs to the message
// (permanent: data or integrity errors, such as an unknown customer) or to the
// storage (transient: connection, timeout, locks, shutdown, configuration).
// The code is a SQLSTATE or a generic label; it never contains data.
func ClassifyStorageError(err error) (permanent bool, code string) {
	var pg *pgconn.PgError
	if errors.As(err, &pg) && len(pg.Code) == 5 {
		switch pg.Code[:2] {
		case "22", "23":
			return true, pg.Code
		}
		return false, pg.Code
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return false, "timeout"
	}
	return false, "unavailable"
}

type historyAction int

const (
	actionAck historyAction = iota
	actionRetry
	actionDeadLetter
)

// decideHistory applies the retry policy to the result of one attempt.
// attempts counts the failed attempts before this one.
func decideHistory(attempts int, err error, delays []time.Duration) (action historyAction, delay time.Duration, reason, code string) {
	if err == nil {
		return actionAck, 0, "", ""
	}
	if errors.Is(err, ErrInvalidContract) {
		return actionDeadLetter, 0, ReasonInvalidContract, "contract"
	}
	permanent, code := ClassifyStorageError(err)
	if permanent {
		return actionDeadLetter, 0, ReasonPermanentStorage, code
	}
	if attempts >= len(delays) {
		return actionDeadLetter, 0, ReasonRetriesExhausted, code
	}
	return actionRetry, delays[attempts], "", code
}

// AttemptsFromHeaders reads x-carcruds-attempts; absent or invalid means 0.
func AttemptsFromHeaders(headers map[string]any) int {
	switch v := headers[HeaderAttempts].(type) {
	case int32:
		return max(int(v), 0)
	case int64:
		return max(int(v), 0)
	case int:
		return max(v, 0)
	case string:
		n, err := strconv.Atoi(v)
		if err == nil && n > 0 {
			return n
		}
	}
	return 0
}

var (
	historyMessages      = prometheus.NewCounterVec(prometheus.CounterOpts{Name: "customers_history_messages_total", Help: "RentalCompleted.v1 processing outcomes: applied, duplicate, retry_scheduled, dead_lettered."}, []string{"outcome"})
	historyDeadLetters   = prometheus.NewCounterVec(prometheus.CounterOpts{Name: "customers_history_dead_letters_total", Help: "Messages sent to the failed queue by reason."}, []string{"reason"})
	historyQueueMessages = prometheus.NewGaugeVec(prometheus.GaugeOpts{Name: "customers_history_queue_messages", Help: "Ready messages per history queue: main, retry (sum of delay queues) and failed."}, []string{"queue"})
	historyConsumerUp    = prometheus.NewGauge(prometheus.GaugeOpts{Name: "customers_history_consumer_up", Help: "1 while the history consumer holds a broker session."})
)

// HistoryMetrics returns the collectors to register with platform.RegisterMetrics.
// Label values start at zero so increase() sees the first event.
func HistoryMetrics() []prometheus.Collector {
	for _, outcome := range []string{"applied", "duplicate", "retry_scheduled", "dead_lettered"} {
		historyMessages.WithLabelValues(outcome)
	}
	for _, reason := range []string{ReasonInvalidContract, ReasonPermanentStorage, ReasonRetriesExhausted} {
		historyDeadLetters.WithLabelValues(reason)
	}
	return []prometheus.Collector{historyMessages, historyDeadLetters, historyQueueMessages, historyConsumerUp}
}
