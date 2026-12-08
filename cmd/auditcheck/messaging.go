package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/google/uuid"
	amqp "github.com/rabbitmq/amqp091-go"
)

const deadQueue = "customers.rental-history.failed"

func broker() (*amqp.Connection, *amqp.Channel, error) {
	value := os.Getenv("AUDIT_AMQP_URL")
	if value == "" && rabbitAddr != "" && os.Getenv("RABBITMQ_PASSWORD") != "" {
		value = (&url.URL{Scheme: "amqp", User: url.UserPassword("carcruds", os.Getenv("RABBITMQ_PASSWORD")), Host: rabbitAddr, Path: "/"}).String()
	}
	u, err := url.Parse(value)
	if value == "" || err != nil {
		return nil, nil, fmt.Errorf("%w: falta AUDIT_AMQP_URL", errSkip)
	}
	if ip := net.ParseIP(u.Hostname()); u.Hostname() != "localhost" && (ip == nil || !ip.IsLoopback()) {
		return nil, nil, errors.New("sólo se admite un broker de loopback")
	}
	conn, err := amqp.DialConfig(value, amqp.Config{Dial: amqp.DefaultDial(3 * time.Second), Heartbeat: 10 * time.Second})
	if err != nil {
		return nil, nil, errors.New("broker local no disponible")
	}
	ch, err := conn.Channel()
	if err != nil {
		conn.Close()
		return nil, nil, errors.New("canal AMQP no disponible")
	}
	return conn, ch, nil
}

func deadCount(ch *amqp.Channel) (int, error) {
	q, err := ch.QueueDeclarePassive(deadQueue, true, false, false, false, nil)
	return q.Messages, err
}

// publish envía cuerpos con confirmación del broker.
func publish(ctx context.Context, ch *amqp.Channel, bodies [][]byte) error {
	if err := ch.Confirm(false); err != nil {
		return err
	}
	confirms := ch.NotifyPublish(make(chan amqp.Confirmation, len(bodies)))
	for _, body := range bodies {
		var e struct {
			EventID string `json:"eventId"`
		}
		_ = json.Unmarshal(body, &e)
		if err := ch.PublishWithContext(ctx, "carcruds.events", "RentalCompleted.v1", true, false, amqp.Publishing{MessageId: e.EventID, ContentType: "application/json", DeliveryMode: amqp.Persistent, Body: body}); err != nil {
			return err
		}
	}
	for range bodies {
		select {
		case c := <-confirms:
			if !c.Ack {
				return errors.New("publicación no confirmada")
			}
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return nil
}

// duplicates reenvía al broker el mismo RentalCompleted.v1 ya aplicado y una
// variante con otro eventId para la misma devolución.
func (a *audit) duplicates(ctx context.Context) error {
	const s = "duplicates"
	if historyReservation == "" {
		if err := a.history(ctx); err != nil {
			return err
		}
	}
	rentals, err := database(ctx, "rentals", true)
	if err != nil {
		return err
	}
	var payload []byte
	err = rentals.QueryRow(ctx, "SELECT payload FROM rental_outbox WHERE event_type='RentalCompleted.v1' AND payload->>'reservationId'=$1", historyReservation).Scan(&payload)
	rentals.Close(context.Background())
	if err != nil {
		return errors.New("evento original no encontrado en outbox")
	}
	conn, ch, err := broker()
	if err != nil {
		if errors.Is(err, errSkip) {
			a.add(check{Scenario: s, Name: "entregas_duplicadas", Status: "SKIP", Observed: err.Error()})
			return nil
		}
		return err
	}
	defer conn.Close()
	before, err := deadCount(ch)
	if err != nil {
		return errors.New("DLQ no declarada")
	}
	var event map[string]any
	_ = json.Unmarshal(payload, &event)
	original := fmt.Sprint(event["eventId"])
	event["eventId"] = uuid.NewString()
	variant, _ := json.Marshal(event)
	if err := publish(ctx, ch, [][]byte{payload, payload, payload, variant}); err != nil {
		return fmt.Errorf("publicación de duplicados: %w", err)
	}
	_ = pause(ctx, 4*time.Second)
	st, err := a.historyState(ctx, historyReservation)
	if err != nil {
		return err
	}
	customers, err := database(ctx, "customers", true)
	if err != nil {
		return err
	}
	variantInbox, _ := count(ctx, customers, "SELECT count(*) FROM customer_inbox WHERE event_id=$1", event["eventId"])
	historyEvent := ""
	_ = customers.QueryRow(ctx, "SELECT event_id FROM customer_rental_history WHERE reservation_id=$1", historyReservation).Scan(&historyEvent)
	customers.Close(context.Background())
	after, _ := deadCount(ch)
	a.record(s, "mismo_evento_tres_reentregas", st.Inbox == 1, "inbox conserva 1 registro del eventId original", fmt.Sprintf("inbox=%d", st.Inbox), map[string]any{"eventId": original, "reservationId": historyReservation})
	a.record(s, "evento_distinto_misma_devolucion", st.History == 1 && historyEvent == original, "historial conserva 1 entrada con el evento original", fmt.Sprintf("historial=%d eventoHistorial=original:%t inboxVariante=%d", st.History, historyEvent == original, variantInbox), nil)
	a.record(s, "duplicados_sin_DLQ", after == before, "DLQ sin cambios", fmt.Sprintf("antes=%d después=%d", before, after), nil)
	return nil
}

// docker ejecuta comandos únicamente sobre el proyecto aislado indicado.
func (a *audit) docker(ctx context.Context, args ...string) (string, error) {
	if !isolated.MatchString(a.project) {
		return "", errors.New("operación Docker rechazada fuera del proyecto aislado")
	}
	out, err := exec.CommandContext(ctx, "docker", args...).CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func (a *audit) container(service string) string { return a.project + "-" + service + "-1" }

func (a *audit) waitHealthy(ctx context.Context, service string, limit time.Duration) error {
	deadline := time.Now().Add(limit)
	for time.Now().Before(deadline) {
		out, err := a.docker(ctx, "inspect", "--format", "{{.State.Status}} {{if .State.Health}}{{.State.Health.Status}}{{end}}", a.container(service))
		if err == nil && (out == "running healthy" || out == "running ") {
			return nil
		}
		_ = pause(ctx, time.Second)
	}
	return fmt.Errorf("%s no recuperó salud", service)
}

func (a *audit) outboxRecovery(ctx context.Context) error {
	const s = "outbox-recovery"
	users, err := a.clientPool(ctx, 1)
	if err != nil {
		return err
	}
	if _, err := a.docker(ctx, "inspect", a.container("rabbitmq")); err != nil {
		return errors.New("contenedor rabbitmq del proyecto aislado no encontrado")
	}
	restore := func() {
		rctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		_, _ = a.docker(rctx, "start", a.container("rabbitmq"))
		_ = a.waitHealthy(rctx, "rabbitmq", 90*time.Second)
	}
	defer restore()
	stoppedAt := time.Time{}
	id, err := a.completedReservation(ctx, users[0], false, func() {
		_, _ = a.docker(ctx, "stop", "--timeout", "5", a.container("rabbitmq"))
		stoppedAt = time.Now()
	})
	if err != nil {
		return err
	}
	_ = pause(ctx, 5*time.Second)
	pending, err := a.historyState(ctx, id)
	if err != nil {
		return err
	}
	a.record(s, "devolucion_aceptada_con_broker_detenido", pending.Outbox == 1, "outbox=1", fmt.Sprintf("outbox=%d", pending.Outbox), map[string]any{"reservationId": id})
	a.record(s, "evento_pendiente_sin_publicar", pending.Published == 0 && pending.History == 0, "published_at nulo e historial ausente", fmt.Sprintf("publicados=%d historial=%d", pending.Published, pending.History), nil)
	if _, err := a.docker(ctx, "start", a.container("rabbitmq")); err != nil {
		return errors.New("no se pudo iniciar rabbitmq")
	}
	startedAt := time.Now()
	if err := a.waitHealthy(ctx, "rabbitmq", 90*time.Second); err != nil {
		return err
	}
	healthyAt := time.Now()
	st, _, err := a.waitHistory(ctx, id, 90*time.Second, func(st historyState) bool { return st.Published == 1 && st.History == 1 })
	if err != nil {
		return err
	}
	recovered := time.Since(startedAt)
	a.record(s, "publicacion_y_aplicacion_tras_recuperar_broker", st.Published == 1 && st.History == 1 && st.Inbox == 1, "publicado, inbox=1 e historial=1",
		fmt.Sprintf("publicados=%d inbox=%d historial=%d; desdeInicioBrokerMs=%d desdeSaludMs=%d brokerDetenidoMs=%d", st.Published, st.Inbox, st.History, recovered.Milliseconds(), time.Since(healthyAt).Milliseconds(), startedAt.Sub(stoppedAt).Milliseconds()), nil)
	return nil
}

// consumerStall bloquea temporalmente customer_inbox mientras llega un evento,
// simulando una demora de almacenamiento de Clientes de pocos segundos.
func (a *audit) consumerStall(ctx context.Context) error {
	const s = "consumer-stall"
	users, err := a.clientPool(ctx, 1)
	if err != nil {
		return err
	}
	conn, ch, err := broker()
	if err != nil {
		return err
	}
	defer conn.Close()
	before, err := deadCount(ch)
	if err != nil {
		return errors.New("DLQ no declarada")
	}
	locker, err := database(ctx, "customers", false)
	if err != nil {
		return err
	}
	defer locker.Close(context.Background())
	var lockErr error
	id, err := a.completedReservation(ctx, users[0], false, func() {
		tx, err := locker.Begin(ctx)
		if err != nil {
			lockErr = err
			return
		}
		if _, err = tx.Exec(ctx, "LOCK TABLE customer_inbox IN ACCESS EXCLUSIVE MODE"); err != nil {
			lockErr = err
			_ = tx.Rollback(ctx)
			return
		}
		go func() {
			_ = pause(context.Background(), 5*time.Second)
			_ = tx.Rollback(context.Background())
		}()
	})
	if lockErr != nil {
		return fmt.Errorf("bloqueo no aplicado: %w", lockErr)
	}
	if err != nil {
		return err
	}
	st, elapsed, err := a.waitHistory(ctx, id, 25*time.Second, func(st historyState) bool { return st.Published == 1 && st.History == 1 })
	if err != nil {
		return err
	}
	after, _ := deadCount(ch)
	a.record(s, "evento_aplicado_tras_demora_de_almacenamiento", st.History == 1 && st.Inbox == 1, "historial=1 al liberar el bloqueo de 5 s",
		fmt.Sprintf("publicados=%d inbox=%d historial=%d DLQ antes=%d después=%d esperaMs=%d", st.Published, st.Inbox, st.History, before, after, elapsed.Milliseconds()), map[string]any{"reservationId": id, "eventId": st.EventID})
	a.record(s, "sin_envio_a_DLQ_por_falla_transitoria", after == before, "DLQ sin cambios", fmt.Sprintf("antes=%d después=%d", before, after), nil)
	return nil
}
