// auditcheck verifica, exclusivamente a través de un gateway local, seguridad
// de sesiones y roles, concurrencia e idempotencia de reservas, historial y
// deduplicación de eventos, frescura de búsqueda bajo carga y el origen de las
// respuestas 503 bajo presión. Las comprobaciones SQL son de sólo lectura.
//
// Nunca imprime ni persiste credenciales, cookies ni JWT. Los escenarios que
// detienen dependencias o bloquean tablas exigen un proyecto aislado
// cc-final-audit-*; el resto crea fixtures propias y las libera al terminar.
package main

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"
	_ "time/tzdata"

	"github.com/Gerpeirone/Car-Cruds/internal/devconfig"
	"github.com/Gerpeirone/Car-Cruds/services/customers/data"
)

type check struct {
	Scenario string         `json:"scenario"`
	Name     string         `json:"name"`
	Status   string         `json:"status"`
	Expected string         `json:"expected,omitempty"`
	Observed string         `json:"observed,omitempty"`
	Detail   map[string]any `json:"detail,omitempty"`
}

type report struct {
	StartedAt string         `json:"startedAtUtc"`
	Finished  string         `json:"finishedAtUtc"`
	Gateway   string         `json:"gateway"`
	Project   string         `json:"project,omitempty"`
	Run       string         `json:"run"`
	Revision  string         `json:"revision,omitempty"`
	Scenarios []string       `json:"scenarios"`
	Checks    []check        `json:"checks"`
	Metrics   map[string]any `json:"metrics,omitempty"`
	Summary   map[string]int `json:"summary"`
}

type audit struct {
	gateway, project, run, outputPath string
	admin, client, gym, service       string
	seed                              []byte
	branch                            *time.Location
	report                            report
	cleanup                           []func(context.Context) error
	requests, rounds, sameKey         int
	freshVehicles, freshReaders       int
	loadPath                          string
	loadLevels                        []int
	loadDuration                      time.Duration
	loadOnce                          bool
	prometheus                        string
	historyDelays                     []time.Duration
	outage, alertsWait                time.Duration
}

var isolated = regexp.MustCompile(`^cc-final-audit-[a-z0-9-]+$`)

func main() { os.Exit(run()) }

func run() int {
	envFile := flag.String("env", ".env", "configuración local; vacío usa sólo el entorno")
	gateway := flag.String("gateway", "", "URL del gateway de loopback (también AUDIT_GATEWAY_URL)")
	project := flag.String("project", "", "proyecto Compose; requerido y aislado (cc-final-audit-*) para escenarios destructivos")
	scenarios := flag.String("scenarios", "security,concurrency,idempotency,history", "lista: security,concurrency,idempotency,history,duplicates,freshness,outbox-recovery,consumer-stall,load,history-outage,history-invalid,history-exhaustion,history-alerts-clear")
	output := flag.String("output", "", "archivo JSON de evidencia")
	requests := flag.Int("requests", 16, "solicitudes simultáneas por carrera (2..32)")
	rounds := flag.Int("rounds", 3, "rondas de carrera (1..10)")
	sameKey := flag.Int("same-key", 12, "solicitudes simultáneas con la misma clave (2..32)")
	freshVehicles := flag.Int("fresh-vehicles", 8, "vehículos escritos en paralelo para frescura (1..32)")
	freshReaders := flag.Int("fresh-readers", 32, "lectores concurrentes de fondo durante frescura (0..128)")
	loadPath := flag.String("load-path", "/v1/vehicles/auto-001", "ruta GET para el escenario load")
	loadLevels := flag.String("load-levels", "64,128", "concurrencias del escenario load")
	loadDuration := flag.Duration("load-duration", 10*time.Second, "duración por etapa del escenario load (1s..60s)")
	loadFile := flag.String("load-paths-file", "", "archivo con una ruta GET por línea, recorridas en turno")
	loadOnce := flag.Bool("load-once", false, "solicitar cada ruta exactamente una vez por etapa, sin límite de duración")
	flag.StringVar(&postgresAddr, "postgres", "", "host:puerto PostgreSQL de loopback; arma las URL con *_DB_PASSWORD si faltan SMOKE_*_DATABASE_URL")
	flag.StringVar(&rabbitAddr, "rabbitmq", "", "host:puerto AMQP de loopback; arma la URL con RABBITMQ_PASSWORD si falta AUDIT_AMQP_URL")
	promURL := flag.String("prometheus", "", "URL de Prometheus de loopback para métricas y alertas del historial")
	delays := flag.String("history-delays", "", "esperas configuradas en HISTORY_RETRY_DELAYS de Clientes; vacío es la política por defecto")
	outage := flag.Duration("outage", 10*time.Second, "duración de la caída de la base de Clientes en history-outage (1s-5m)")
	alertsWait := flag.Duration("alerts-wait", 17*time.Minute, "espera máxima de history-alerts-clear")
	flag.Parse()
	if err := devconfig.Load(*envFile); err != nil {
		fmt.Println("FAIL configuración:", err)
		return 2
	}
	address := *gateway
	if address == "" {
		address = os.Getenv("AUDIT_GATEWAY_URL")
	}
	if !loopbackURL(address) {
		fmt.Println("FAIL configuración: se requiere un gateway HTTP de loopback")
		return 2
	}
	branch, err := time.LoadLocation("America/Buenos_Aires")
	if err != nil {
		fmt.Println("FAIL configuración: zona horaria")
		return 2
	}
	a := &audit{gateway: strings.TrimRight(address, "/"), project: *project, outputPath: *output, branch: branch,
		admin: os.Getenv("AUTH_ADMIN_TOKEN"), client: os.Getenv("AUTH_CLIENT_TOKEN"), gym: os.Getenv("AUTH_GYM_TOKEN"), service: os.Getenv("AUTH_SERVICE_TOKEN"),
		requests: *requests, rounds: *rounds, sameKey: *sameKey, freshVehicles: *freshVehicles, freshReaders: *freshReaders, loadPath: *loadPath, loadDuration: *loadDuration}
	if a.requests < 2 || a.requests > 32 || a.rounds < 1 || a.rounds > 10 || a.sameKey < 2 || a.sameKey > 32 || a.freshVehicles < 1 || a.freshVehicles > 32 || a.freshReaders < 0 || a.freshReaders > 128 || a.loadDuration < time.Second || a.loadDuration > time.Minute {
		fmt.Println("FAIL configuración: parámetros fuera de rango")
		return 2
	}
	a.loadOnce = *loadOnce
	a.historyDelays, err = data.ParseRetryDelays(*delays)
	if err != nil || *outage < time.Second || *outage > 5*time.Minute || *alertsWait < 0 || *alertsWait > 19*time.Minute {
		fmt.Println("FAIL configuración: -history-delays, -outage o -alerts-wait fuera de rango")
		return 2
	}
	a.outage, a.alertsWait = *outage, *alertsWait
	if *promURL != "" {
		if !loopbackURL(*promURL) {
			fmt.Println("FAIL configuración: se requiere Prometheus de loopback")
			return 2
		}
		a.prometheus = *promURL
	}
	if *loadFile != "" {
		raw, err := os.ReadFile(*loadFile)
		if err != nil {
			fmt.Println("FAIL configuración: archivo de rutas")
			return 2
		}
		a.loadPath = strings.TrimSpace(string(raw))
	}
	for _, text := range strings.Split(*loadLevels, ",") {
		var n int
		if _, err := fmt.Sscanf(strings.TrimSpace(text), "%d", &n); err != nil || n < 1 || n > 512 {
			fmt.Println("FAIL configuración: concurrencia de carga inválida")
			return 2
		}
		a.loadLevels = append(a.loadLevels, n)
	}
	if len(a.admin) < 24 || len(a.client) < 24 || len(a.service) < 24 {
		fmt.Println("FAIL configuración: faltan credenciales de aplicación locales")
		return 2
	}
	if seed, err := hex.DecodeString(os.Getenv("JWT_SIGNING_SEED")); err == nil && len(seed) == ed25519.SeedSize {
		a.seed = seed
	}
	buf := make([]byte, 6)
	_, _ = rand.Read(buf)
	a.run = hex.EncodeToString(buf)
	a.report = report{StartedAt: time.Now().UTC().Format(time.RFC3339), Gateway: a.gateway, Project: a.project, Run: a.run, Revision: os.Getenv("AUDIT_REVISION"), Metrics: map[string]any{}, Summary: map[string]int{}}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
	defer cancel()
	fmt.Printf("RUN audit=%s gateway=%s project=%s\n", a.run, a.gateway, a.project)
	known := map[string]func(context.Context) error{
		"security": a.security, "concurrency": a.concurrency, "idempotency": a.idempotency, "history": a.history,
		"duplicates": a.duplicates, "freshness": a.freshness, "outbox-recovery": a.outboxRecovery, "consumer-stall": a.consumerStall, "load": a.load,
		"history-outage": a.historyOutage, "history-invalid": a.historyInvalid, "history-exhaustion": a.historyExhaustion, "history-alerts-clear": a.historyAlertsClear,
	}
	destructive := map[string]bool{"outbox-recovery": true, "consumer-stall": true, "load": true, "history-outage": true, "history-invalid": true, "history-exhaustion": true}
	for _, name := range strings.Split(*scenarios, ",") {
		name = strings.TrimSpace(name)
		fn := known[name]
		if fn == nil {
			fmt.Println("FAIL configuración: escenario desconocido", name)
			return 2
		}
		if destructive[name] && !isolated.MatchString(a.project) {
			fmt.Println("FAIL configuración: el escenario", name, "requiere -project cc-final-audit-*")
			return 2
		}
		a.report.Scenarios = append(a.report.Scenarios, name)
	}
	failed := false
	for _, name := range a.report.Scenarios {
		fmt.Println("== escenario", name)
		if err := known[name](ctx); err != nil {
			a.record(name, "ejecución", false, "escenario completo", err.Error(), nil)
			failed = true
		}
	}
	cleanCtx, cleanCancel := context.WithTimeout(context.Background(), 2*time.Minute)
	for i := len(a.cleanup) - 1; i >= 0; i-- {
		if err := a.cleanup[i](cleanCtx); err != nil {
			a.record("cleanup", "limpieza", false, "fixtures liberadas", err.Error(), nil)
			failed = true
		}
	}
	cleanCancel()
	for _, c := range a.report.Checks {
		a.report.Summary[c.Status]++
		if c.Status == "FAIL" {
			failed = true
		}
	}
	a.report.Finished = time.Now().UTC().Format(time.RFC3339)
	if a.outputPath != "" {
		raw, _ := json.MarshalIndent(a.report, "", "  ")
		if err := os.WriteFile(a.outputPath, append(raw, '\n'), 0o644); err != nil {
			fmt.Println("FAIL evidencia no escrita")
			failed = true
		}
	}
	fmt.Printf("RESUMEN audit=%s %v\n", a.run, a.report.Summary)
	if failed {
		return 1
	}
	return 0
}

// record guarda un resultado. status PASS/FAIL según ok; INFO se usa para
// comportamientos documentados que no constituyen criterio de aceptación.
func (a *audit) record(scenario, name string, ok bool, expected, observed string, detail map[string]any) {
	status := "PASS"
	if !ok {
		status = "FAIL"
	}
	a.add(check{Scenario: scenario, Name: name, Status: status, Expected: expected, Observed: observed, Detail: detail})
}

func (a *audit) info(scenario, name, observed string, detail map[string]any) {
	a.add(check{Scenario: scenario, Name: name, Status: "INFO", Observed: observed, Detail: detail})
}

func (a *audit) add(c check) {
	a.report.Checks = append(a.report.Checks, c)
	fmt.Printf("%s %s/%s esperado=%q observado=%q\n", c.Status, c.Scenario, c.Name, c.Expected, c.Observed)
}

func (a *audit) today() time.Time { return time.Now().In(a.branch) }

func day(t time.Time, offset int) string { return t.AddDate(0, 0, offset).Format("2006-01-02") }

func pause(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

var errSkip = errors.New("omitido")

var postgresAddr, rabbitAddr string
