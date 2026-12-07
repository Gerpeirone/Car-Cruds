package data

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

// HistoryTopology names the RabbitMQ resources of the history consumer. The
// main and failed queues keep the arguments declared since ADR-005/016, so a
// running broker accepts the declaration unchanged.
type HistoryTopology struct {
	EventsExchange string
	RoutingKey     string
	Queue          string
	FailedExchange string
	FailedQueue    string
}

func DefaultHistoryTopology() HistoryTopology {
	return HistoryTopology{EventsExchange: "carcruds.events", RoutingKey: "RentalCompleted.v1", Queue: "customers.rental-history", FailedExchange: "carcruds.failed", FailedQueue: "customers.rental-history.failed"}
}

// RetryQueue is the delay queue for one wait. Its TTL is part of the name, so
// a changed policy declares new queues instead of conflicting with old ones.
func (t HistoryTopology) RetryQueue(delay time.Duration) string {
	return fmt.Sprintf("%s.retry.%dms", t.Queue, delay.Milliseconds())
}

// HistoryRecorder applies one event; applied is false for a known eventId.
type HistoryRecorder interface {
	ApplyRental(ctx context.Context, event RentalCompleted, payload []byte) (applied bool, err error)
}

// HistoryConsumer records RentalCompleted.v1 in the customer history.
//
// One attempt runs per delivery. A transient storage failure republishes the
// message to a delay queue whose TTL returns it to the main queue later, with
// the attempt count in a header; the consumer never waits in-process and never
// requeues immediately. Contract or integrity failures, and transient failures
// after the last delay, go to the durable failed queue with the reason. The
// copy is confirmed by the broker before the original is acknowledged; a
// crash in between only duplicates the message, and the inbox absorbs it.
type HistoryConsumer struct {
	Recorder       HistoryRecorder
	Topology       HistoryTopology
	Delays         []time.Duration
	AttemptTimeout time.Duration
	Prefetch       int
	PollInterval   time.Duration
}

func (c *HistoryConsumer) defaults() {
	if c.AttemptTimeout <= 0 {
		c.AttemptTimeout = 2 * time.Second
	}
	if c.Prefetch <= 0 {
		c.Prefetch = 16
	}
	if c.PollInterval <= 0 {
		c.PollInterval = 5 * time.Second
	}
}

// Run keeps a broker session open until ctx ends, reconnecting with a
// bounded backoff.
func (c *HistoryConsumer) Run(ctx context.Context, url string) {
	c.defaults()
	backoff := time.Second
	for ctx.Err() == nil {
		started := time.Now()
		if err := c.session(ctx, url); err != nil && ctx.Err() == nil {
			slog.Warn("history_consumer_disconnected", "service", "customers", "result", "retrying", "retry_in_ms", backoff.Milliseconds())
		}
		if time.Since(started) > time.Minute {
			backoff = time.Second
		}
		if !pause(ctx, backoff) {
			return
		}
		backoff = min(backoff*2, 30*time.Second)
	}
}

func pause(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

// DeclareHistoryTopology declares exchanges, queues and bindings. It is
// idempotent and shared with cmd/historyreplay.
func DeclareHistoryTopology(channel *amqp.Channel, t HistoryTopology, delays []time.Duration) error {
	if err := channel.ExchangeDeclare(t.EventsExchange, "topic", true, false, false, false, nil); err != nil {
		return err
	}
	if err := channel.ExchangeDeclare(t.FailedExchange, "direct", true, false, false, false, nil); err != nil {
		return err
	}
	if _, err := channel.QueueDeclare(t.FailedQueue, true, false, false, false, nil); err != nil {
		return err
	}
	if err := channel.QueueBind(t.FailedQueue, t.Queue, t.FailedExchange, false, nil); err != nil {
		return err
	}
	if _, err := channel.QueueDeclare(t.Queue, true, false, false, false, amqp.Table{"x-dead-letter-exchange": t.FailedExchange, "x-dead-letter-routing-key": t.Queue}); err != nil {
		return err
	}
	if err := channel.QueueBind(t.Queue, t.RoutingKey, t.EventsExchange, false, nil); err != nil {
		return err
	}
	for _, delay := range delays {
		args := amqp.Table{"x-message-ttl": delay.Milliseconds(), "x-dead-letter-exchange": "", "x-dead-letter-routing-key": t.Queue}
		if _, err := channel.QueueDeclare(t.RetryQueue(delay), true, false, false, false, args); err != nil {
			return err
		}
	}
	return nil
}

func (c *HistoryConsumer) session(ctx context.Context, url string) error {
	connection, err := amqp.DialConfig(url, amqp.Config{Dial: amqp.DefaultDial(2 * time.Second), Heartbeat: 10 * time.Second})
	if err != nil {
		return err
	}
	defer connection.Close()
	channel, err := connection.Channel()
	if err != nil {
		return err
	}
	defer channel.Close()
	if err = DeclareHistoryTopology(channel, c.Topology, c.Delays); err != nil {
		return err
	}
	publisher, err := connection.Channel()
	if err != nil {
		return err
	}
	defer publisher.Close()
	if err = publisher.Confirm(false); err != nil {
		return err
	}
	if err = channel.Qos(c.Prefetch, 0, false); err != nil {
		return err
	}
	deliveries, err := channel.Consume(c.Topology.Queue, "", false, false, false, false, nil)
	if err != nil {
		return err
	}
	sessionCtx, stop := context.WithCancel(ctx)
	defer stop()
	go c.observeQueues(sessionCtx, connection)
	historyConsumerUp.Set(1)
	defer historyConsumerUp.Set(0)
	for {
		select {
		case <-ctx.Done():
			return nil
		case delivery, open := <-deliveries:
			if !open {
				return amqp.ErrClosed
			}
			if err := c.handle(ctx, publisher, delivery); err != nil {
				// The unacknowledged delivery returns to the queue when the
				// channel closes; Run reconnects after its backoff.
				return err
			}
		}
	}
}

func (c *HistoryConsumer) handle(ctx context.Context, publisher *amqp.Channel, d amqp.Delivery) error {
	attempts := AttemptsFromHeaders(d.Headers)
	event, err := ParseRentalCompleted(d.Body)
	applied := false
	if err == nil {
		work, cancel := context.WithTimeout(ctx, c.AttemptTimeout)
		applied, err = c.Recorder.ApplyRental(work, event, d.Body)
		cancel()
		if ctx.Err() != nil {
			return ctx.Err()
		}
	}
	action, delay, reason, code := decideHistory(attempts, err, c.Delays)
	switch action {
	case actionAck:
		if err := d.Ack(false); err != nil {
			return err
		}
		if applied {
			historyMessages.WithLabelValues("applied").Inc()
			slog.Info("history_message_applied", "service", "customers", "event_id", event.EventID, "attempt", attempts+1)
		} else {
			historyMessages.WithLabelValues("duplicate").Inc()
			slog.Info("history_message_duplicate", "service", "customers", "event_id", event.EventID)
		}
		return nil
	case actionRetry:
		headers := forwardHeaders(d.Headers)
		headers[HeaderAttempts] = int32(attempts + 1)
		headers[HeaderLastError] = code
		if err := publishCopy(ctx, publisher, "", c.Topology.RetryQueue(delay), d, headers); err != nil {
			return err
		}
		if err := d.Ack(false); err != nil {
			return err
		}
		historyMessages.WithLabelValues("retry_scheduled").Inc()
		slog.Warn("history_message_retry_scheduled", "service", "customers", "event_id", event.EventID, "attempt", attempts+1, "retry_in_ms", delay.Milliseconds(), "error_code", code)
		return nil
	default:
		headers := forwardHeaders(d.Headers)
		headers[HeaderAttempts] = int32(attempts + 1)
		headers[HeaderFailureReason] = reason
		headers[HeaderLastError] = code
		headers[HeaderFailedAt] = time.Now().UTC().Format(time.RFC3339)
		if err := publishCopy(ctx, publisher, c.Topology.FailedExchange, c.Topology.Queue, d, headers); err != nil {
			return err
		}
		if err := d.Ack(false); err != nil {
			return err
		}
		historyMessages.WithLabelValues("dead_lettered").Inc()
		historyDeadLetters.WithLabelValues(reason).Inc()
		slog.Error("history_message_failed", "service", "customers", "event_id", event.EventID, "reason", reason, "attempts", attempts+1, "error_code", code)
		return nil
	}
}

// forwardHeaders keeps application headers (such as trace context) and drops
// broker bookkeeping from previous dead-lettering.
func forwardHeaders(in amqp.Table) amqp.Table {
	out := amqp.Table{}
	maps.Copy(out, in)
	for _, key := range []string{"x-death", "x-first-death-exchange", "x-first-death-queue", "x-first-death-reason", "x-last-death-exchange", "x-last-death-queue", "x-last-death-reason"} {
		delete(out, key)
	}
	return out
}

// PublishCopy republishes a delivery persistently and waits for the broker
// confirmation, so the caller acknowledges the original only after the copy
// is durable.
func publishCopy(ctx context.Context, channel *amqp.Channel, exchange, key string, d amqp.Delivery, headers amqp.Table) error {
	return PublishConfirmed(ctx, channel, exchange, key, amqp.Publishing{Headers: headers, ContentType: d.ContentType, ContentEncoding: d.ContentEncoding, DeliveryMode: amqp.Persistent, CorrelationId: d.CorrelationId, MessageId: d.MessageId, Timestamp: d.Timestamp, Type: d.Type, AppId: d.AppId, Body: d.Body})
}

// PublishConfirmed requires a channel in confirm mode.
func PublishConfirmed(ctx context.Context, channel *amqp.Channel, exchange, key string, message amqp.Publishing) error {
	wait, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	confirmation, err := channel.PublishWithDeferredConfirmWithContext(wait, exchange, key, false, false, message)
	if err != nil {
		return err
	}
	acked, err := confirmation.WaitContext(wait)
	if err != nil {
		return err
	}
	if !acked {
		return errors.New("el broker rechazó la publicación")
	}
	return nil
}

// observeQueues publishes queue depths for alerts. Passive declarations use a
// dedicated channel because a failed one closes it.
func (c *HistoryConsumer) observeQueues(ctx context.Context, connection *amqp.Connection) {
	channel, err := connection.Channel()
	if err != nil {
		return
	}
	defer channel.Close()
	ticker := time.NewTicker(c.PollInterval)
	defer ticker.Stop()
	for {
		main, failed, retry, err := HistoryQueueDepths(channel, c.Topology, c.Delays)
		if err != nil {
			return
		}
		historyQueueMessages.WithLabelValues("main").Set(float64(main))
		historyQueueMessages.WithLabelValues("retry").Set(float64(retry))
		historyQueueMessages.WithLabelValues("failed").Set(float64(failed))
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// HistoryQueueDepths returns ready messages in the main, failed and retry queues.
func HistoryQueueDepths(channel *amqp.Channel, t HistoryTopology, delays []time.Duration) (main, failed, retry int, err error) {
	q, err := channel.QueueDeclarePassive(t.Queue, true, false, false, false, nil)
	if err != nil {
		return 0, 0, 0, err
	}
	main = q.Messages
	if q, err = channel.QueueDeclarePassive(t.FailedQueue, true, false, false, false, nil); err != nil {
		return 0, 0, 0, err
	}
	failed = q.Messages
	for _, delay := range delays {
		if q, err = channel.QueueDeclarePassive(t.RetryQueue(delay), true, false, false, false, nil); err != nil {
			return 0, 0, 0, err
		}
		retry += q.Messages
	}
	return main, failed, retry, nil
}
