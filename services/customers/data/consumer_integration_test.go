package data

import (
	"context"
	"errors"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/Gerpeirone/Car-Cruds/internal/platform"
	amqp "github.com/rabbitmq/amqp091-go"
)

// flakyRecorder fails the configured events with a transient error a fixed
// number of times (or always with -1) before delegating to PostgreSQL.
type flakyRecorder struct {
	repo  *Repository
	mu    sync.Mutex
	fail  map[string]int
	calls map[string]int
}

func (f *flakyRecorder) ApplyRental(ctx context.Context, e RentalCompleted, payload []byte) (bool, error) {
	f.mu.Lock()
	f.calls[e.EventID]++
	remaining := f.fail[e.EventID]
	if remaining > 0 {
		f.fail[e.EventID] = remaining - 1
	}
	f.mu.Unlock()
	if remaining != 0 {
		return false, errors.New("dial tcp: connection refused")
	}
	return f.repo.ApplyRental(ctx, e, payload)
}

func (f *flakyRecorder) set(eventID string, failures int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.fail[eventID] = failures
}

func (f *flakyRecorder) count(eventID string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls[eventID]
}

func waitFor(t *testing.T, what string, timeout time.Duration, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("timeout esperando %s", what)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// Runs the consumer against a real RabbitMQ and PostgreSQL with its own
// exchanges and queues, so a Clientes instance on the same broker is unaffected.
func TestRealBrokerHistoryRetryDeadLetterAndReplay(t *testing.T) {
	url := os.Getenv("TEST_AMQP_URL")
	if url == "" {
		t.Skip("TEST_AMQP_URL requiere RabbitMQ real")
	}
	pool, _ := isolatedCustomers(t)
	ctx := context.Background()
	if err := SeedDemo(ctx, pool); err != nil {
		t.Fatal(err)
	}
	suffix := platform.UUID()[:8]
	topology := HistoryTopology{EventsExchange: "test.events." + suffix, RoutingKey: "RentalCompleted.v1", Queue: "test.history." + suffix, FailedExchange: "test.failed." + suffix, FailedQueue: "test.history." + suffix + ".failed"}
	delays := []time.Duration{300 * time.Millisecond, 600 * time.Millisecond}
	connection, err := amqp.Dial(url)
	if err != nil {
		t.Fatal("RabbitMQ real no disponible")
	}
	t.Cleanup(func() { _ = connection.Close() }) // runs after the cleanup below
	channel, err := connection.Channel()
	if err != nil {
		t.Fatal(err)
	}
	if err = DeclareHistoryTopology(channel, topology, delays); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cleanup, err := connection.Channel()
		if err != nil {
			return
		}
		defer cleanup.Close()
		for _, q := range []string{topology.Queue, topology.FailedQueue, topology.RetryQueue(delays[0]), topology.RetryQueue(delays[1])} {
			_, _ = cleanup.QueueDelete(q, false, false, false)
		}
		_ = cleanup.ExchangeDelete(topology.EventsExchange, false, false)
		_ = cleanup.ExchangeDelete(topology.FailedExchange, false, false)
	})
	if err = channel.Confirm(false); err != nil {
		t.Fatal(err)
	}
	recorder := &flakyRecorder{repo: &Repository{Pool: pool}, fail: map[string]int{}, calls: map[string]int{}}
	running, stop := context.WithCancel(ctx)
	t.Cleanup(stop)
	consumer := &HistoryConsumer{Recorder: recorder, Topology: topology, Delays: delays, PollInterval: 100 * time.Millisecond}
	go consumer.Run(running, url)

	publish := func(body string) {
		t.Helper()
		if err := PublishConfirmed(ctx, channel, topology.EventsExchange, topology.RoutingKey, amqp.Publishing{ContentType: "application/json", DeliveryMode: amqp.Persistent, Body: []byte(body)}); err != nil {
			t.Fatal(err)
		}
	}
	event := func(id, reservation, customer string) string {
		return `{"eventId":"` + id + `","type":"RentalCompleted.v1","reservationId":"` + reservation + `","customerId":"` + customer + `"}`
	}
	history := func(reservation string) int {
		var n int
		if err := pool.QueryRow(ctx, "SELECT count(*) FROM customer_rental_history WHERE reservation_id=$1", reservation).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	failedDepth := func() int {
		q, err := channel.QueueDeclarePassive(topology.FailedQueue, true, false, false, false, nil)
		if err != nil {
			t.Fatal(err)
		}
		return q.Messages
	}
	inspect := func() map[string]ReplayItem {
		t.Helper()
		report, err := ReplayFailedHistory(ctx, channel, topology, ReplayOptions{})
		if err != nil {
			t.Fatal(err)
		}
		items := map[string]ReplayItem{}
		for _, item := range report.Items {
			key := item.EventID
			if !item.Valid {
				key = "invalid"
			}
			items[key] = item
		}
		return items
	}

	// Two transient failures recover through both delay queues.
	recorder.set("ev-recover", 2)
	began := time.Now()
	publish(event("ev-recover", "res-recover", "cli-001"))
	waitFor(t, "recuperación diferida", 10*time.Second, func() bool { return history("res-recover") == 1 })
	if calls, elapsed := recorder.count("ev-recover"), time.Since(began); calls != 3 || elapsed < 900*time.Millisecond {
		t.Fatalf("recovery must use deferred retries: calls=%d elapsed=%s", calls, elapsed)
	}

	// The same event and another event for the same reservation keep one entry.
	publish(event("ev-recover", "res-recover", "cli-001"))
	publish(event("ev-other", "res-recover", "cli-001"))
	waitFor(t, "duplicados procesados", 5*time.Second, func() bool { return recorder.count("ev-other") == 1 && recorder.count("ev-recover") == 4 })
	if history("res-recover") != 1 {
		t.Fatal("duplicates must not add history")
	}

	// Invalid contract and unknown customer fail without retries.
	publish(`{"eventId":"ev-invalid","type":"RentalCompleted.v1"}`)
	publish(event("ev-permanent", "res-permanent", "cli-missing-"+suffix))
	// A storage outage longer than the policy exhausts the retries.
	recorder.set("ev-exhaust", -1)
	publish(event("ev-exhaust", "res-exhaust", "cli-001"))
	waitFor(t, "tres mensajes fallidos", 10*time.Second, func() bool { return failedDepth() == 3 })
	items := inspect()
	if items["invalid"].Reason != ReasonInvalidContract || items["invalid"].Attempts != 1 {
		t.Fatalf("invalid: %+v", items["invalid"])
	}
	if p := items["ev-permanent"]; p.Reason != ReasonPermanentStorage || p.LastError != "23503" || p.Attempts != 1 || recorder.count("ev-permanent") != 1 {
		t.Fatalf("permanent: %+v calls=%d", p, recorder.count("ev-permanent"))
	}
	if e := items["ev-exhaust"]; e.Reason != ReasonRetriesExhausted || e.Attempts != 3 || recorder.count("ev-exhaust") != 3 || e.FailedAt == "" {
		t.Fatalf("exhausted: %+v calls=%d", e, recorder.count("ev-exhaust"))
	}
	// Inspection returns the messages to the queue (asynchronously) unapplied.
	waitFor(t, "fallidos conservados tras inspección", 5*time.Second, func() bool { return failedDepth() == 3 })
	if history("res-exhaust") != 0 {
		t.Fatal("inspection must not apply messages")
	}

	// After storage recovers, replaying only that event restores the history.
	recorder.set("ev-exhaust", 0)
	report, err := ReplayFailedHistory(ctx, channel, topology, ReplayOptions{Apply: true, EventIDs: map[string]bool{"ev-exhaust": true}})
	if err != nil || report.Replayed != 1 || report.Inspected != 3 {
		t.Fatalf("replay: %+v %v", report, err)
	}
	waitFor(t, "historial reprocesado", 5*time.Second, func() bool { return history("res-exhaust") == 1 })
	waitFor(t, "fallidos restantes", 5*time.Second, func() bool { return failedDepth() == 2 })
	// Replaying everything again keeps the invalid message and cannot duplicate.
	report, err = ReplayFailedHistory(ctx, channel, topology, ReplayOptions{Apply: true})
	if err != nil || report.Replayed != 1 {
		t.Fatalf("second replay: %+v %v", report, err)
	}
	waitFor(t, "permanente vuelve a fallidos", 5*time.Second, func() bool { return recorder.count("ev-permanent") == 2 && failedDepth() == 2 })
	items = inspect()
	if items["ev-permanent"].Replays != 1 || items["ev-permanent"].Reason != ReasonPermanentStorage || items["invalid"].Action != "kept-invalid" {
		t.Fatalf("after replay: %+v", items)
	}
	if history("res-exhaust") != 1 || history("res-recover") != 1 || history("res-permanent") != 0 {
		t.Fatal("history must hold one entry per completed rental")
	}
	// Discarding returns the invalid body and keeps the valid message.
	report, err = ReplayFailedHistory(ctx, channel, topology, ReplayOptions{Apply: true, DiscardInvalid: true, EventIDs: map[string]bool{"none": true}})
	if err != nil || report.Discarded != 1 || report.Replayed != 0 {
		t.Fatalf("discard: %+v %v", report, err)
	}
	for _, item := range report.Items {
		if item.Action == "discarded-invalid" && string(item.Body) != `{"eventId":"ev-invalid","type":"RentalCompleted.v1"}` {
			t.Fatalf("discarded body not reported: %q", item.Body)
		}
	}
	waitFor(t, "sólo el permanente en fallidos", 5*time.Second, func() bool { return failedDepth() == 1 })
}
