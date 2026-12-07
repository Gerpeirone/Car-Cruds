package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/Gerpeirone/Car-Cruds/services/customers/data"
	"github.com/jackc/pgx/v5"
	amqp "github.com/rabbitmq/amqp091-go"
)

var historyAlerts = []string{"HistorialMensajesFallidos", "HistorialReintentosAgotados", "HistorialReintentosPendientes", "ConsumidorHistorialDesconectado"}

// promGet consulta la API HTTP de Prometheus de loopback (-prometheus).
func (a *audit) promGet(ctx context.Context, path string, params url.Values, out any) error {
	if a.prometheus == "" {
		return fmt.Errorf("%w: falta -prometheus", errSkip)
	}
	req, err := http.NewRequestWithContext(ctx, "GET", strings.TrimRight(a.prometheus, "/")+path+"?"+params.Encode(), nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return errors.New("Prometheus no disponible")
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("Prometheus respondió %d", resp.StatusCode)
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

// promValue devuelve el primer valor de una consulta instantánea; NaN-free.
func (a *audit) promValue(ctx context.Context, expr string) (float64, error) {
	var body struct {
		Data struct {
			Result []struct {
				Value [2]any `json:"value"`
			} `json:"result"`
		} `json:"data"`
	}
	if err := a.promGet(ctx, "/api/v1/query", url.Values{"query": {expr}}, &body); err != nil {
		return 0, err
	}
	if len(body.Data.Result) == 0 {
		return 0, nil
	}
	return strconv.ParseFloat(fmt.Sprint(body.Data.Result[0].Value[1]), 64)
}

// alertStates devuelve pending/firing por alerta; las ausentes están inactivas.
func (a *audit) alertStates(ctx context.Context) (map[string]string, error) {
	var body struct {
		Data struct {
			Alerts []struct {
				Labels map[string]string `json:"labels"`
				State  string            `json:"state"`
			} `json:"alerts"`
		} `json:"data"`
	}
	if err := a.promGet(ctx, "/api/v1/alerts", url.Values{}, &body); err != nil {
		return nil, err
	}
	states := map[string]string{}
	for _, alert := range body.Data.Alerts {
		if states[alert.Labels["alertname"]] != "firing" {
			states[alert.Labels["alertname"]] = alert.State
		}
	}
	return states, nil
}

// waitAlert espera que una alerta alcance el estado indicado ("firing" o "inactive").
func (a *audit) waitAlert(ctx context.Context, name, want string, limit time.Duration) (string, time.Duration, error) {
	started := time.Now()
	for {
		states, err := a.alertStates(ctx)
		if err != nil {
			return "", time.Since(started), err
		}
		state := states[name]
		if state == "" {
			state = "inactive"
		}
		if state == want || time.Since(started) > limit {
			return state, time.Since(started), nil
		}
		if err := pause(ctx, 2*time.Second); err != nil {
			return state, time.Since(started), err
		}
	}
}

// adminDatabase abre PostgreSQL como superusuario sólo en el proyecto aislado
// y sólo si -postgres es el puerto publicado por ese proyecto.
func (a *audit) adminDatabase(ctx context.Context) (*pgx.Conn, error) {
	published, err := a.docker(ctx, "port", a.container("postgres"), "5432")
	if err != nil {
		return nil, errors.New("PostgreSQL del proyecto aislado no encontrado")
	}
	if postgresAddr == "" || !strings.Contains(published, postgresAddr) {
		return nil, fmt.Errorf("-postgres %s no pertenece al proyecto %s (%s)", postgresAddr, a.project, published)
	}
	host, _, err := net.SplitHostPort(postgresAddr)
	if ip := net.ParseIP(host); err != nil || ip == nil || !ip.IsLoopback() {
		return nil, errors.New("sólo se admite PostgreSQL de loopback")
	}
	if os.Getenv("POSTGRES_PASSWORD") == "" {
		return nil, errors.New("falta POSTGRES_PASSWORD del proyecto aislado")
	}
	cfg, err := pgx.ParseConfig((&url.URL{Scheme: "postgres", User: url.UserPassword("postgres", os.Getenv("POSTGRES_PASSWORD")), Host: postgresAddr, Path: "/postgres", RawQuery: "sslmode=disable"}).String())
	if err != nil {
		return nil, errors.New("configuración PostgreSQL inválida")
	}
	cfg.ConnectTimeout = 3 * time.Second
	conn, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		return nil, errors.New("PostgreSQL de administración no disponible")
	}
	return conn, nil
}

// customersOutage deja la base customers sin aceptar conexiones y corta las
// existentes: Clientes no puede leer ni escribir; Alquileres sigue operando.
// restore siempre reabre la base, aun ante errores.
func (a *audit) customersOutage(ctx context.Context) (restore func(), err error) {
	admin, err := a.adminDatabase(ctx)
	if err != nil {
		return func() {}, err
	}
	restore = func() {
		rctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		_, _ = admin.Exec(rctx, "ALTER DATABASE customers ALLOW_CONNECTIONS true")
		_ = admin.Close(rctx)
	}
	if _, err = admin.Exec(ctx, "ALTER DATABASE customers ALLOW_CONNECTIONS false"); err != nil {
		restore()
		return func() {}, errors.New("no se pudo cerrar la base customers")
	}
	if _, err = admin.Exec(ctx, "SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname='customers' AND pid<>pg_backend_pid()"); err != nil {
		restore()
		return func() {}, errors.New("no se pudieron cortar las conexiones de customers")
	}
	return restore, nil
}

func (a *audit) topology() data.HistoryTopology { return data.DefaultHistoryTopology() }

func (a *audit) retryDepth(ch *amqp.Channel) (int, error) {
	_, _, retry, err := data.HistoryQueueDepths(ch, a.topology(), a.historyDelays)
	return retry, err
}

func (a *audit) publishedEvent(ctx context.Context, reservationID string, limit time.Duration) (historyState, error) {
	deadline := time.Now().Add(limit)
	for {
		rentals, err := database(ctx, "rentals", true)
		if err != nil {
			return historyState{}, err
		}
		var st historyState
		_ = rentals.QueryRow(ctx, "SELECT count(*), count(published_at), coalesce(max(event_id::text),'') FROM rental_outbox WHERE event_type='RentalCompleted.v1' AND payload->>'reservationId'=$1", reservationID).Scan(&st.Outbox, &st.Published, &st.EventID)
		rentals.Close(context.Background())
		if st.Published == 1 || time.Now().After(deadline) {
			return st, nil
		}
		if err := pause(ctx, 200*time.Millisecond); err != nil {
			return st, err
		}
	}
}

func sumDelays(delays []time.Duration) time.Duration {
	var total time.Duration
	for _, d := range delays {
		total += d
	}
	return total
}

// historyOutage provoca una caída de la base de Clientes durante -outage y
// comprueba el reintento diferido, la ausencia de DLQ y la recuperación.
func (a *audit) historyOutage(ctx context.Context) error {
	s := fmt.Sprintf("history-outage-%s", a.outage)
	users, err := a.clientPool(ctx, 1)
	if err != nil {
		return err
	}
	conn, ch, err := broker()
	if err != nil {
		return err
	}
	defer conn.Close()
	deadBefore, err := deadCount(ch)
	if err != nil {
		return errors.New("DLQ no declarada")
	}
	retriedBefore, _ := a.promValue(ctx, `sum(customers_history_messages_total{outcome="retry_scheduled"})`)
	restore := func() {}
	var outageErr error
	var outageStart time.Time
	id, err := a.completedReservation(ctx, users[0], false, func() {
		restore, outageErr = a.customersOutage(ctx)
		outageStart = time.Now()
	})
	defer func() { restore() }()
	if outageErr != nil {
		return outageErr
	}
	if err != nil {
		return err
	}
	pub, err := a.publishedEvent(ctx, id, 15*time.Second)
	if err != nil {
		return err
	}
	a.record(s, "devolucion_publicada_con_clientes_caido", pub.Outbox == 1 && pub.Published == 1, "outbox publicado aunque Clientes no tenga base", fmt.Sprintf("outbox=%d publicados=%d", pub.Outbox, pub.Published), map[string]any{"reservationId": id, "eventId": pub.EventID})
	deferred, waited := 0, time.Duration(0)
	for started := time.Now(); time.Since(started) < 15*time.Second; {
		if deferred, err = a.retryDepth(ch); err != nil || deferred > 0 {
			waited = time.Since(started)
			break
		}
		_ = pause(ctx, 200*time.Millisecond)
	}
	a.record(s, "evento_en_cola_de_reintento", deferred > 0, "mensaje en una cola de espera, no en reintento inmediato", fmt.Sprintf("enEspera=%d tras %dms", deferred, waited.Milliseconds()), nil)
	if a.outage >= 50*time.Second && a.prometheus != "" {
		state, after, err := a.waitAlert(ctx, "HistorialReintentosPendientes", "firing", a.outage-time.Since(outageStart)-2*time.Second)
		if err == nil {
			a.record(s, "alerta_reintentos_pendientes_activa", state == "firing", "HistorialReintentosPendientes en firing durante la caída", fmt.Sprintf("estado=%s tras %dms", state, after.Milliseconds()), nil)
		}
	}
	if rest := a.outage - time.Since(outageStart); rest > 0 {
		_ = pause(ctx, rest)
	}
	deadDuring, _ := deadCount(ch)
	a.record(s, "sin_DLQ_durante_la_caida", deadDuring == deadBefore, "DLQ sin cambios al superar el límite anterior de ~3,6 s", fmt.Sprintf("caídaMs=%d DLQ antes=%d durante=%d", time.Since(outageStart).Milliseconds(), deadBefore, deadDuring), nil)
	restore()
	restore = func() {}
	restoredAt := time.Now()
	limit := sumDelays(a.historyDelays) + time.Minute
	st, _, err := a.waitHistory(ctx, id, limit, func(st historyState) bool { return st.History == 1 })
	if err != nil {
		return err
	}
	deadAfter, _ := deadCount(ch)
	a.record(s, "historial_recuperado_automaticamente", st.History == 1 && st.Inbox == 1, "historial=1 e inbox=1 sin intervención",
		fmt.Sprintf("historial=%d inbox=%d desdeRestauraciónMs=%d desdeCaídaMs=%d", st.History, st.Inbox, time.Since(restoredAt).Milliseconds(), time.Since(outageStart).Milliseconds()), nil)
	a.record(s, "sin_DLQ_tras_recuperar", deadAfter == deadBefore, "DLQ sin cambios", fmt.Sprintf("antes=%d después=%d", deadBefore, deadAfter), nil)
	if a.prometheus != "" {
		_ = pause(ctx, 6*time.Second)
		retriedAfter, err := a.promValue(ctx, `sum(customers_history_messages_total{outcome="retry_scheduled"})`)
		if err == nil {
			a.record(s, "metrica_reintentos_programados", retriedAfter > retriedBefore, "customers_history_messages_total{outcome=retry_scheduled} aumenta", fmt.Sprintf("antes=%.0f después=%.0f", retriedBefore, retriedAfter), nil)
		}
	}
	if a.outage >= 50*time.Second && a.prometheus != "" {
		state, after, err := a.waitAlert(ctx, "HistorialReintentosPendientes", "inactive", 2*time.Minute)
		if err == nil {
			a.record(s, "alerta_reintentos_pendientes_se_resuelve", state == "inactive", "HistorialReintentosPendientes vuelve a inactive", fmt.Sprintf("estado=%s tras %dms", state, after.Milliseconds()), nil)
		}
	}
	return nil
}

// historyInvalid publica mensajes fuera del contrato: van a la DLQ sin
// reintentos, con el motivo registrado, y no afectan el historial.
func (a *audit) historyInvalid(ctx context.Context) error {
	const s = "history-invalid"
	conn, ch, err := broker()
	if err != nil {
		return err
	}
	defer conn.Close()
	before, err := deadCount(ch)
	if err != nil {
		return errors.New("DLQ no declarada")
	}
	invalidBefore, _ := a.promValue(ctx, `sum(customers_history_dead_letters_total{reason="invalid_contract"})`)
	retriedBefore, _ := a.promValue(ctx, `sum(customers_history_messages_total{outcome="retry_scheduled"})`)
	bodies := [][]byte{
		[]byte(`{"eventId":"audit-invalid-json-` + a.run),
		[]byte(`{"eventId":"audit-invalid-type-` + a.run + `","type":"RentalCancelled.v1","reservationId":"audit-res","customerId":"audit-cli"}`),
		[]byte(`{"eventId":"audit-invalid-fields-` + a.run + `","type":"RentalCompleted.v1"}`),
	}
	if err := publish(ctx, ch, bodies); err != nil {
		return err
	}
	after := before
	for started := time.Now(); time.Since(started) < 15*time.Second && after < before+3; {
		_ = pause(ctx, 200*time.Millisecond)
		after, _ = deadCount(ch)
	}
	a.record(s, "invalidos_a_DLQ", after == before+3, "3 mensajes nuevos en la cola de fallidos", fmt.Sprintf("antes=%d después=%d", before, after), nil)
	inspector, err := conn.Channel()
	if err != nil {
		return err
	}
	defer inspector.Close()
	if err := inspector.Confirm(false); err != nil {
		return err
	}
	report, err := data.ReplayFailedHistory(ctx, inspector, a.topology(), data.ReplayOptions{Limit: 1000})
	if err != nil {
		return err
	}
	invalid := 0
	for _, item := range report.Items {
		if !item.Valid && item.Reason == data.ReasonInvalidContract && item.Attempts == 1 && item.Action == "kept-invalid" {
			invalid++
		}
	}
	a.record(s, "motivo_invalid_contract_sin_reintentos", invalid >= 3, ">=3 inválidos con motivo invalid_contract, 1 intento y excluidos del reproceso", fmt.Sprintf("inválidos=%d inspeccionados=%d", invalid, report.Inspected), nil)
	if a.prometheus != "" {
		_ = pause(ctx, 7*time.Second)
		invalidAfter, err1 := a.promValue(ctx, `sum(customers_history_dead_letters_total{reason="invalid_contract"})`)
		retriedAfter, err2 := a.promValue(ctx, `sum(customers_history_messages_total{outcome="retry_scheduled"})`)
		if err1 == nil && err2 == nil {
			a.record(s, "metricas_invalidos", invalidAfter-invalidBefore == 3 && retriedAfter == retriedBefore, "dead_letters{invalid_contract} +3 y ningún reintento programado", fmt.Sprintf("inválidos %.0f→%.0f reintentos %.0f→%.0f", invalidBefore, invalidAfter, retriedBefore, retriedAfter), nil)
		}
		state, waited, err := a.waitAlert(ctx, "HistorialMensajesFallidos", "firing", time.Minute)
		if err == nil {
			a.record(s, "alerta_mensajes_fallidos_activa", state == "firing", "HistorialMensajesFallidos en firing", fmt.Sprintf("estado=%s tras %dms", state, waited.Milliseconds()), nil)
		}
	}
	return nil
}

// historyExhaustion mantiene caída la base de Clientes más allá de toda la
// política (-history-delays debe coincidir con HISTORY_RETRY_DELAYS del
// servicio) y reprocesa el evento después de restaurarla.
func (a *audit) historyExhaustion(ctx context.Context) error {
	const s = "history-exhaustion"
	total := sumDelays(a.historyDelays)
	if total > 2*time.Minute {
		a.add(check{Scenario: s, Name: "politica_corta", Status: "SKIP", Observed: "requiere -history-delays (y HISTORY_RETRY_DELAYS) con suma <= 2m"})
		return nil
	}
	users, err := a.clientPool(ctx, 1)
	if err != nil {
		return err
	}
	conn, ch, err := broker()
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err := a.retryDepth(ch); err != nil {
		return errors.New("las colas de espera de -history-delays no existen: Clientes no usa esa política")
	}
	ch, err = conn.Channel()
	if err != nil {
		return err
	}
	deadBefore, err := deadCount(ch)
	if err != nil {
		return errors.New("DLQ no declarada")
	}
	restore := func() {}
	var outageErr error
	var outageStart time.Time
	id, err := a.completedReservation(ctx, users[0], false, func() {
		restore, outageErr = a.customersOutage(ctx)
		outageStart = time.Now()
	})
	defer func() { restore() }()
	if outageErr != nil {
		return outageErr
	}
	if err != nil {
		return err
	}
	pub, err := a.publishedEvent(ctx, id, 15*time.Second)
	if err != nil {
		return err
	}
	deadNow := deadBefore
	for time.Since(outageStart) < total+45*time.Second && deadNow <= deadBefore {
		_ = pause(ctx, 500*time.Millisecond)
		deadNow, _ = deadCount(ch)
	}
	exhaustedAfter := time.Since(outageStart)
	a.record(s, "evento_a_DLQ_al_agotar_politica", deadNow == deadBefore+1, "1 mensaje nuevo en la cola de fallidos tras la última espera", fmt.Sprintf("DLQ %d→%d tras %dms (suma de esperas %dms)", deadBefore, deadNow, exhaustedAfter.Milliseconds(), total.Milliseconds()), map[string]any{"reservationId": id, "eventId": pub.EventID})
	inspector, err := conn.Channel()
	if err != nil {
		return err
	}
	defer inspector.Close()
	if err := inspector.Confirm(false); err != nil {
		return err
	}
	report, err := data.ReplayFailedHistory(ctx, inspector, a.topology(), data.ReplayOptions{Limit: 1000, EventIDs: map[string]bool{pub.EventID: true}})
	if err != nil {
		return err
	}
	var item data.ReplayItem
	for _, it := range report.Items {
		if it.EventID == pub.EventID {
			item = it
		}
	}
	a.record(s, "motivo_y_intentos_registrados", item.Reason == data.ReasonRetriesExhausted && item.Attempts == len(a.historyDelays)+1 && item.LastError != "" && item.FailedAt != "",
		fmt.Sprintf("retries_exhausted con %d intentos", len(a.historyDelays)+1), fmt.Sprintf("motivo=%s intentos=%d ultimoError=%s fallidoEn=%s", item.Reason, item.Attempts, item.LastError, item.FailedAt), nil)
	if a.prometheus != "" {
		for _, name := range []string{"HistorialReintentosAgotados", "HistorialMensajesFallidos"} {
			state, waited, err := a.waitAlert(ctx, name, "firing", time.Minute)
			if err == nil {
				a.record(s, "alerta_"+name, state == "firing", name+" en firing", fmt.Sprintf("estado=%s tras %dms", state, waited.Milliseconds()), nil)
			}
		}
	}
	restore()
	restore = func() {}
	_ = pause(ctx, 10*time.Second)
	st, err := a.historyState(ctx, id)
	if err != nil {
		return err
	}
	a.record(s, "sin_aplicacion_automatica_tras_agotar", st.History == 0 && st.Inbox == 0, "el evento agotado espera el reproceso explícito", fmt.Sprintf("historial=%d inbox=%d", st.History, st.Inbox), nil)
	replay, err := data.ReplayFailedHistory(ctx, inspector, a.topology(), data.ReplayOptions{Apply: true, Limit: 1000, EventIDs: map[string]bool{pub.EventID: true}})
	if err != nil {
		return err
	}
	st, elapsed, err := a.waitHistory(ctx, id, 30*time.Second, func(st historyState) bool { return st.History == 1 })
	if err != nil {
		return err
	}
	a.record(s, "reproceso_restaura_historial", replay.Replayed == 1 && st.History == 1 && st.Inbox == 1, "1 reprocesado; historial=1 e inbox=1", fmt.Sprintf("reprocesados=%d historial=%d inbox=%d esperaMs=%d", replay.Replayed, st.History, st.Inbox, elapsed.Milliseconds()), nil)
	deadAfter := -1
	for started := time.Now(); time.Since(started) < 10*time.Second && deadAfter != deadBefore; {
		deadAfter, _ = deadCount(ch)
		_ = pause(ctx, 300*time.Millisecond)
	}
	a.record(s, "DLQ_vuelve_al_valor_previo", deadAfter == deadBefore, "la cola de fallidos pierde sólo el mensaje reprocesado", fmt.Sprintf("antes=%d después=%d", deadBefore, deadAfter), nil)
	again, err := data.ReplayFailedHistory(ctx, inspector, a.topology(), data.ReplayOptions{Apply: true, Limit: 1000, EventIDs: map[string]bool{pub.EventID: true}})
	if err != nil {
		return err
	}
	rentals, err := database(ctx, "rentals", true)
	if err != nil {
		return err
	}
	var payload []byte
	err = rentals.QueryRow(ctx, "SELECT payload FROM rental_outbox WHERE event_type='RentalCompleted.v1' AND payload->>'reservationId'=$1", id).Scan(&payload)
	rentals.Close(context.Background())
	if err != nil {
		return errors.New("evento original no encontrado")
	}
	if err := publish(ctx, ch, [][]byte{payload}); err != nil {
		return err
	}
	_ = pause(ctx, 4*time.Second)
	st, err = a.historyState(ctx, id)
	if err != nil {
		return err
	}
	a.record(s, "reproceso_repetido_sin_duplicar", again.Replayed == 0 && st.History == 1 && st.Inbox == 1, "segundo reproceso sin mensajes y reentrega duplicada absorbida", fmt.Sprintf("segundoReproceso=%d historial=%d inbox=%d", again.Replayed, st.History, st.Inbox), nil)
	return nil
}

// historyAlertsClear espera que las alertas del historial vuelvan a inactive.
func (a *audit) historyAlertsClear(ctx context.Context) error {
	const s = "history-alerts-clear"
	started := time.Now()
	for _, name := range historyAlerts {
		remaining := a.alertsWait - time.Since(started)
		state, _, err := a.waitAlert(ctx, name, "inactive", max(remaining, 0))
		if err != nil {
			return err
		}
		a.record(s, "alerta_inactiva_"+name, state == "inactive", "inactive", fmt.Sprintf("estado=%s a los %dms", state, time.Since(started).Milliseconds()), nil)
	}
	return nil
}
