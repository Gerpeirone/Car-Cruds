package data

import (
	"context"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

// ReplayOptions selects failed history messages to return to the main queue.
type ReplayOptions struct {
	Apply    bool            // false: inspect only
	Limit    int             // messages inspected in one run
	EventIDs map[string]bool // empty: every valid message
	// DiscardInvalid removes messages outside the contract (with Apply). Their
	// bodies are returned in the report so the caller can keep them.
	DiscardInvalid bool
}

// ReplayItem describes one failed message without its payload.
type ReplayItem struct {
	EventID       string `json:"eventId,omitempty"`
	ReservationID string `json:"reservationId,omitempty"`
	Reason        string `json:"reason"`
	LastError     string `json:"lastError,omitempty"`
	FailedAt      string `json:"failedAt,omitempty"`
	Attempts      int    `json:"attempts"`
	Replays       int    `json:"replays"`
	Valid         bool   `json:"valid"`
	Action        string `json:"action"` // replayed, selected, kept, kept-invalid, discarded-invalid
	Body          []byte `json:"discardedBody,omitempty"`
}

type ReplayReport struct {
	FailedBefore int          `json:"failedBefore"`
	Inspected    int          `json:"inspected"`
	Replayed     int          `json:"replayed"`
	Discarded    int          `json:"discarded"`
	Items        []ReplayItem `json:"items"`
}

// ReplayFailedHistory inspects up to Limit messages of the failed queue and,
// with Apply, republishes the selected valid ones to the main queue with the
// attempt count reset and x-carcruds-replays incremented. Each copy is
// confirmed before its original is acknowledged; the rest are returned to the
// failed queue in order when the run ends. Messages outside the contract are
// never replayed: they would fail again. The consumer's inbox keeps a single
// history entry even if a message is replayed twice. channel must be in
// confirm mode.
func ReplayFailedHistory(ctx context.Context, channel *amqp.Channel, t HistoryTopology, opts ReplayOptions) (ReplayReport, error) {
	if opts.Limit <= 0 {
		opts.Limit = 100
	}
	report := ReplayReport{Items: []ReplayItem{}}
	// Publishing to a missing queue through the default exchange would drop
	// the message, so the main queue must exist before anything is moved.
	if _, err := channel.QueueDeclarePassive(t.Queue, true, false, false, false, nil); err != nil {
		return report, err
	}
	q, err := channel.QueueDeclarePassive(t.FailedQueue, true, false, false, false, nil)
	if err != nil {
		return report, err
	}
	report.FailedBefore = q.Messages
	var kept []amqp.Delivery
	defer func() {
		for _, d := range kept {
			_ = d.Nack(false, true)
		}
	}()
	for report.Inspected < min(report.FailedBefore, opts.Limit) {
		if err := ctx.Err(); err != nil {
			return report, err
		}
		d, ok, err := channel.Get(t.FailedQueue, false)
		if err != nil {
			return report, err
		}
		if !ok {
			break
		}
		report.Inspected++
		item := describeFailed(d)
		selected := item.Valid && (len(opts.EventIDs) == 0 || opts.EventIDs[item.EventID])
		if !item.Valid && opts.DiscardInvalid && opts.Apply {
			if err := d.Ack(false); err != nil {
				return report, err
			}
			item.Action = "discarded-invalid"
			item.Body = d.Body
			report.Discarded++
			report.Items = append(report.Items, item)
			continue
		}
		switch {
		case !item.Valid:
			item.Action = "kept-invalid"
		case !selected:
			item.Action = "kept"
		case !opts.Apply:
			item.Action = "selected"
		}
		if !selected || !opts.Apply {
			kept = append(kept, d)
			report.Items = append(report.Items, item)
			continue
		}
		headers := forwardHeaders(d.Headers)
		for _, key := range []string{HeaderAttempts, HeaderFailureReason, HeaderLastError, HeaderFailedAt} {
			delete(headers, key)
		}
		headers[HeaderReplays] = int32(item.Replays + 1)
		message := amqp.Publishing{Headers: headers, ContentType: d.ContentType, ContentEncoding: d.ContentEncoding, DeliveryMode: amqp.Persistent, CorrelationId: d.CorrelationId, MessageId: d.MessageId, Timestamp: d.Timestamp, Type: d.Type, AppId: d.AppId, Body: d.Body}
		if err := PublishConfirmed(ctx, channel, "", t.Queue, message); err != nil {
			kept = append(kept, d)
			return report, err
		}
		if err := d.Ack(false); err != nil {
			return report, err
		}
		item.Action = "replayed"
		report.Replayed++
		report.Items = append(report.Items, item)
	}
	return report, nil
}

func describeFailed(d amqp.Delivery) ReplayItem {
	item := ReplayItem{Attempts: AttemptsFromHeaders(d.Headers), Replays: AttemptsFromHeaders(map[string]any{HeaderAttempts: d.Headers[HeaderReplays]})}
	item.Reason, _ = d.Headers[HeaderFailureReason].(string)
	item.LastError, _ = d.Headers[HeaderLastError].(string)
	item.FailedAt, _ = d.Headers[HeaderFailedAt].(string)
	if item.Reason == "" {
		// Dead-lettered by the broker before reasons were recorded.
		item.Reason = "legacy"
		if deaths, ok := d.Headers["x-death"].([]any); ok && len(deaths) > 0 {
			if death, ok := deaths[0].(amqp.Table); ok {
				if at, ok := death["time"].(time.Time); ok {
					item.FailedAt = at.UTC().Format(time.RFC3339)
				}
			}
		}
	}
	if event, err := ParseRentalCompleted(d.Body); err == nil {
		item.Valid = true
		item.EventID = event.EventID
		item.ReservationID = event.ReservationID
	}
	return item
}
