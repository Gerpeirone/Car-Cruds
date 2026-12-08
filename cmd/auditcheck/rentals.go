package main

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

var clientsMu sync.Mutex
var clients []*user

// clientPool reutiliza cuentas client registradas en esta ejecución.
func (a *audit) clientPool(ctx context.Context, n int) ([]*user, error) {
	clientsMu.Lock()
	defer clientsMu.Unlock()
	for len(clients) < n {
		u, err := a.register(ctx, fmt.Sprintf("pool%d", len(clients)))
		if err != nil {
			return nil, err
		}
		clients = append(clients, u)
	}
	return clients[:n], nil
}

type intent struct {
	path string
	who  auth
	body map[string]any
	key  string
}

// parallel libera todas las solicitudes a la vez después de una barrera.
func (a *audit) parallel(ctx context.Context, intents []intent) []reply {
	out := make([]reply, len(intents))
	start := make(chan struct{})
	var ready, done sync.WaitGroup
	for i, in := range intents {
		ready.Add(1)
		done.Add(1)
		go func(i int, in intent) {
			defer done.Done()
			ready.Done()
			<-start
			out[i] = a.do(ctx, "POST", in.path, in.who, in.body, in.key)
		}(i, in)
	}
	ready.Wait()
	close(start)
	done.Wait()
	return out
}

func statuses(replies []reply) string {
	counts := map[string]int{}
	for _, r := range replies {
		counts[r.summary()]++
	}
	keys := make([]string, 0, len(counts))
	for k := range counts {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%s×%d", k, counts[k]))
	}
	return strings.Join(parts, ", ")
}

func (a *audit) concurrency(ctx context.Context) error {
	const s = "concurrency"
	users, err := a.clientPool(ctx, 2)
	if err != nil {
		return err
	}
	rentals, err := database(ctx, "rentals", true)
	if err != nil && !errors.Is(err, errSkip) {
		return err
	}
	if rentals != nil {
		defer rentals.Close(context.Background())
	}
	firstAttempt503 := 0
	for round := 1; round <= a.rounds; round++ {
		v, err := a.newVehicle(ctx, "AuditConc"+a.run)
		if err != nil {
			return err
		}
		intents := make([]intent, a.requests)
		for i := range intents {
			intents[i] = intent{"/v1/me/reservations", users[i%2].session(), a.booking(v.ID, 10, 2), fmt.Sprintf("audit-race-%s-%d-%d", a.run, round, i)}
		}
		replies := a.parallel(ctx, intents)
		initial := statuses(replies)
		// Un 503 es incierto: se resuelve con la misma clave y la misma carga.
		final := make([]reply, len(replies))
		retried := 0
		for i, r := range replies {
			for attempt := 0; attempt < 3 && (r.Status == 503 || r.transport); attempt++ {
				if attempt == 0 {
					firstAttempt503++
				}
				retried++
				_ = pause(ctx, time.Duration(attempt+1)*100*time.Millisecond)
				r = a.do(ctx, "POST", intents[i].path, intents[i].who, intents[i].body, intents[i].key)
			}
			final[i] = r
		}
		wins, conflicts := 0, 0
		var winner reservation
		for _, r := range final {
			switch {
			case r.Status == 201:
				wins++
				_ = r.decode(&winner)
			case r.Status == 409 && r.Code == "VEHICLE_UNAVAILABLE":
				conflicts++
			}
		}
		if winner.ID != "" {
			a.cleanup = append(a.cleanup, a.release(winner.ID))
		}
		name := fmt.Sprintf("carrera_%d_solicitudes_ronda_%d", a.requests, round)
		a.record(s, name, wins == 1 && conflicts == a.requests-1, fmt.Sprintf("1×201 y %d×409 VEHICLE_UNAVAILABLE (tras resolver 503 con la misma clave)", a.requests-1),
			fmt.Sprintf("inicial: %s; final: %s; reintentos=%d", initial, statuses(final), retried), map[string]any{"vehicleId": v.ID, "reservationId": winner.ID})
		if rentals != nil {
			res, _ := count(ctx, rentals, "SELECT count(*) FROM rental_reservations WHERE vehicle_id=$1", v.ID)
			agenda, _ := count(ctx, rentals, "SELECT count(*) FROM rental_agenda WHERE vehicle_id=$1 AND occupied", v.ID)
			pattern := fmt.Sprintf("audit-race-%s-%d-%%", a.run, round)
			keys, _ := count(ctx, rentals, "SELECT count(*) FROM rental_idempotency WHERE key LIKE $1", pattern)
			created, _ := count(ctx, rentals, "SELECT count(*) FROM rental_idempotency WHERE key LIKE $1 AND response_status=201", pattern)
			a.record(s, name+"_sql", res == 1 && agenda == 1 && keys == a.requests && created == 1, fmt.Sprintf("1 reserva, 1 agenda ocupada; %d respuestas durables (1×201, resto 409)", a.requests), fmt.Sprintf("reservas=%d agenda=%d claves=%d claves201=%d", res, agenda, keys, created), nil)
		}
	}
	a.record(s, "primer_intento_sin_503", firstAttempt503 == 0, "sólo 201/409 en el primer intento", fmt.Sprintf("%d respuestas 503 en el primer intento sobre %d", firstAttempt503, a.requests*a.rounds), nil)

	// Vehículos distintos en paralelo: todos deben confirmarse.
	var intents []intent
	for i := 0; i < 4; i++ {
		v, err := a.newVehicle(ctx, "AuditConc"+a.run)
		if err != nil {
			return err
		}
		intents = append(intents, intent{"/v1/me/reservations", users[i%2].session(), a.booking(v.ID, 10, 2), fmt.Sprintf("audit-diff-%s-%d", a.run, i)})
	}
	replies := a.parallel(ctx, intents)
	ok := true
	for _, r := range replies {
		var v reservation
		ok = ok && r.Status == 201 && r.decode(&v) == nil
		if v.ID != "" {
			a.cleanup = append(a.cleanup, a.release(v.ID))
		}
	}
	a.record(s, "vehiculos_distintos_en_paralelo", ok, "4×201", statuses(replies), nil)

	// Reserva y mantenimiento simultáneos sobre el mismo período.
	v, err := a.newVehicle(ctx, "AuditConc"+a.run)
	if err != nil {
		return err
	}
	period := a.booking(v.ID, 15, 2)
	maint := map[string]any{"vehicleId": v.ID, "startsOn": period["startsOn"], "endsOn": period["endsOn"]}
	pair := a.parallel(ctx, []intent{{"/v1/me/reservations", users[0].session(), period, "audit-mx-" + a.run}, {"/v1/maintenance", bearer(a.admin), maint, "audit-mxm-" + a.run}})
	won := 0
	for i, r := range pair {
		if r.Status == 201 {
			won++
			if i == 0 {
				var res reservation
				_ = r.decode(&res)
				a.cleanup = append(a.cleanup, a.release(res.ID))
			}
		}
	}
	a.record(s, "reserva_vs_mantenimiento", won == 1, "exactamente un 201 y un 409", statuses(pair), nil)
	return nil
}

func (a *audit) idempotency(ctx context.Context) error {
	const s = "idempotency"
	users, err := a.clientPool(ctx, 2)
	if err != nil {
		return err
	}
	rentals, err := database(ctx, "rentals", true)
	if err != nil && !errors.Is(err, errSkip) {
		return err
	}
	if rentals != nil {
		defer rentals.Close(context.Background())
	}
	v, err := a.newVehicle(ctx, "AuditIdem"+a.run)
	if err != nil {
		return err
	}
	key := "audit-same-" + a.run
	body := a.booking(v.ID, 20, 3)
	intents := make([]intent, a.sameKey)
	for i := range intents {
		intents[i] = intent{"/v1/me/reservations", users[0].session(), body, key}
	}
	replies := a.parallel(ctx, intents)
	ids := map[string]bool{}
	all201 := true
	retried := 0
	for i, r := range replies {
		for attempt := 0; attempt < 3 && (r.Status == 503 || r.transport); attempt++ {
			retried++
			_ = pause(ctx, 100*time.Millisecond)
			r = a.do(ctx, "POST", intents[i].path, intents[i].who, intents[i].body, intents[i].key)
		}
		var res reservation
		all201 = all201 && r.Status == 201 && r.decode(&res) == nil
		ids[res.ID] = true
	}
	var first reservation
	for id := range ids {
		first.ID = id
	}
	if first.ID != "" {
		a.cleanup = append(a.cleanup, a.release(first.ID))
	}
	a.record(s, fmt.Sprintf("misma_clave_%d_simultaneas", a.sameKey), all201 && len(ids) == 1, "todas 201 con el mismo id", fmt.Sprintf("%s; ids distintos=%d; reintentos503=%d", statuses(replies), len(ids), retried), map[string]any{"reservationId": first.ID})
	if rentals != nil {
		res, _ := count(ctx, rentals, "SELECT count(*) FROM rental_reservations WHERE vehicle_id=$1", v.ID)
		agenda, _ := count(ctx, rentals, "SELECT count(*) FROM rental_agenda WHERE vehicle_id=$1", v.ID)
		keys, _ := count(ctx, rentals, "SELECT count(*) FROM rental_idempotency WHERE key=$1", key)
		a.record(s, "misma_clave_sql", res == 1 && agenda == 1 && keys == 1, "1 reserva, 1 agenda, 1 clave", fmt.Sprintf("reservas=%d agenda=%d claves=%d", res, agenda, keys), nil)
	}
	replay := a.do(ctx, "POST", "/v1/me/reservations", users[0].session(), body, key)
	var again reservation
	_ = replay.decode(&again)
	a.record(s, "reintento_secuencial", replay.Status == 201 && again.ID == first.ID, "201 con el mismo id", replay.summary(), nil)
	changed := a.booking(v.ID, 20, 4)
	other := a.do(ctx, "POST", "/v1/me/reservations", users[0].session(), changed, key)
	a.record(s, "misma_clave_otra_carga", other.Status == 409 && other.Code == "IDEMPOTENCY_KEY_REUSED", "409 IDEMPOTENCY_KEY_REUSED", other.summary(), nil)
	// Misma clave usada por otra cuenta: el alcance es por cuenta.
	v2, err := a.newVehicle(ctx, "AuditIdem"+a.run)
	if err != nil {
		return err
	}
	scoped := a.do(ctx, "POST", "/v1/me/reservations", users[1].session(), a.booking(v2.ID, 20, 3), key)
	var foreign reservation
	_ = scoped.decode(&foreign)
	if foreign.ID != "" {
		a.cleanup = append(a.cleanup, a.release(foreign.ID))
	}
	a.record(s, "misma_clave_otra_cuenta", scoped.Status == 201 && foreign.ID != first.ID && foreign.CustomerID == users[1].ID, "201 independiente para la otra cuenta", scoped.summary(), nil)
	// Dos cargas distintas simultáneas con la misma clave.
	v3, err := a.newVehicle(ctx, "AuditIdem"+a.run)
	if err != nil {
		return err
	}
	k3 := "audit-split-" + a.run
	pair := a.parallel(ctx, []intent{{"/v1/me/reservations", users[0].session(), a.booking(v3.ID, 20, 2), k3}, {"/v1/me/reservations", users[0].session(), a.booking(v3.ID, 25, 2), k3}})
	won := 0
	for _, r := range pair {
		if r.Status == 201 {
			won++
			var res reservation
			_ = r.decode(&res)
			a.cleanup = append(a.cleanup, a.release(res.ID))
		}
	}
	reused := (pair[0].Status == 409 && pair[0].Code == "IDEMPOTENCY_KEY_REUSED") || (pair[1].Status == 409 && pair[1].Code == "IDEMPOTENCY_KEY_REUSED")
	a.record(s, "misma_clave_cargas_distintas_simultaneas", won == 1 && reused, "1×201 y 1×409 IDEMPOTENCY_KEY_REUSED", statuses(pair), nil)
	// Respuesta original preservada después de cancelar.
	cancel := a.do(ctx, "DELETE", "/v1/me/reservations/"+first.ID, users[0].session(), nil, "")
	a.expect(s, "cancelacion_propia", cancel, 200)
	afterCancel := a.do(ctx, "POST", "/v1/me/reservations", users[0].session(), body, key)
	var preserved reservation
	_ = afterCancel.decode(&preserved)
	a.record(s, "reintento_tras_cancelar_devuelve_respuesta_original", afterCancel.Status == 201 && preserved.ID == first.ID && preserved.Status == "RESERVED", "201 con la respuesta original (RESERVED) sin nueva reserva", afterCancel.summary()+" "+preserved.Status, nil)
	if rentals != nil {
		res, _ := count(ctx, rentals, "SELECT count(*) FROM rental_reservations WHERE vehicle_id=$1", v.ID)
		a.record(s, "sin_reserva_nueva_tras_reintento", res == 1, "1 reserva", fmt.Sprintf("reservas=%d", res), nil)
	}
	a.expect(s, "sin_clave", a.do(ctx, "POST", "/v1/me/reservations", users[0].session(), a.booking(v.ID, 70, 1), ""), 400)
	a.expect(s, "clave_129_caracteres", a.do(ctx, "POST", "/v1/me/reservations", users[0].session(), a.booking(v.ID, 70, 1), strings.Repeat("k", 129)), 400)
	a.expect(s, "precio_esperado_incorrecto", a.do(ctx, "POST", "/v1/me/reservations", users[0].session(), map[string]any{"vehicleId": v.ID, "startsOn": day(a.today(), 80), "endsOn": day(a.today(), 81), "expectedTotalMinor": rate + 1}, "audit-price-"+a.run), 409)
	return nil
}

// completedReservation crea, retira y devuelve una reserva de hoy; devuelve su id.
func (a *audit) completedReservation(ctx context.Context, u *user, returnTwice bool, beforeReturn func()) (string, error) {
	v, err := a.newVehicle(ctx, "AuditHist"+a.run)
	if err != nil {
		return "", err
	}
	created := a.do(ctx, "POST", "/v1/me/reservations", u.session(), a.booking(v.ID, 0, 1), "audit-hist-"+v.ID)
	var r reservation
	if created.Status != 201 || created.decode(&r) != nil {
		return "", fmt.Errorf("reserva para historial: %s", created.summary())
	}
	a.cleanup = append(a.cleanup, a.release(r.ID))
	if p := a.do(ctx, "POST", "/v1/reservations/"+r.ID+"/pickup", bearer(a.admin), nil, ""); p.Status != 200 {
		return r.ID, fmt.Errorf("retiro: %s", p.summary())
	}
	if beforeReturn != nil {
		beforeReturn()
	}
	times := 1
	if returnTwice {
		times = 2
	}
	for i := 0; i < times; i++ {
		if p := a.do(ctx, "POST", "/v1/reservations/"+r.ID+"/return", bearer(a.admin), nil, ""); p.Status != 200 {
			return r.ID, fmt.Errorf("devolución: %s", p.summary())
		}
	}
	return r.ID, nil
}

type historyState struct {
	Outbox, Published, Inbox, History int
	EventID                           string
}

func (a *audit) historyState(ctx context.Context, reservationID string) (historyState, error) {
	var st historyState
	rentals, err := database(ctx, "rentals", true)
	if err != nil {
		return st, err
	}
	defer rentals.Close(context.Background())
	customers, err := database(ctx, "customers", true)
	if err != nil {
		return st, err
	}
	defer customers.Close(context.Background())
	_ = rentals.QueryRow(ctx, "SELECT count(*), count(published_at), coalesce(max(event_id::text),'') FROM rental_outbox WHERE event_type='RentalCompleted.v1' AND payload->>'reservationId'=$1", reservationID).Scan(&st.Outbox, &st.Published, &st.EventID)
	st.History, _ = count(ctx, customers, "SELECT count(*) FROM customer_rental_history WHERE reservation_id=$1", reservationID)
	if st.EventID != "" {
		st.Inbox, _ = count(ctx, customers, "SELECT count(*) FROM customer_inbox WHERE event_id=$1", st.EventID)
	}
	return st, nil
}

func (a *audit) waitHistory(ctx context.Context, reservationID string, limit time.Duration, done func(historyState) bool) (historyState, time.Duration, error) {
	started := time.Now()
	for {
		st, err := a.historyState(ctx, reservationID)
		if err != nil {
			return st, time.Since(started), err
		}
		if done(st) || time.Since(started) > limit {
			return st, time.Since(started), nil
		}
		if err := pause(ctx, 200*time.Millisecond); err != nil {
			return st, time.Since(started), err
		}
	}
}

func (a *audit) history(ctx context.Context) error {
	const s = "history"
	users, err := a.clientPool(ctx, 1)
	if err != nil {
		return err
	}
	id, err := a.completedReservation(ctx, users[0], true, nil)
	if err != nil {
		return err
	}
	st, elapsed, err := a.waitHistory(ctx, id, 15*time.Second, func(st historyState) bool { return st.Published == 1 && st.History == 1 })
	if err != nil {
		if errors.Is(err, errSkip) {
			a.add(check{Scenario: s, Name: "historial", Status: "SKIP", Observed: err.Error()})
			return nil
		}
		return err
	}
	a.record(s, "devolucion_repetida_un_evento_outbox", st.Outbox == 1, "1 RentalCompleted.v1 en outbox", fmt.Sprintf("outbox=%d", st.Outbox), map[string]any{"reservationId": id})
	a.record(s, "outbox_publicado", st.Published == 1, "published_at definido", fmt.Sprintf("publicados=%d", st.Published), nil)
	a.record(s, "inbox_un_registro", st.Inbox == 1, "1 event_id en inbox", fmt.Sprintf("inbox=%d", st.Inbox), nil)
	a.record(s, "historial_una_entrada_por_devolucion", st.History == 1, "1 entrada", fmt.Sprintf("historial=%d; observadoEnMs=%d", st.History, elapsed.Milliseconds()), map[string]any{"eventId": st.EventID})
	historyReservation = id
	return nil
}

var historyReservation string
