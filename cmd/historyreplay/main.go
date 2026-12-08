// Command historyreplay inspects and reprocesses RentalCompleted.v1 messages
// held in customers.rental-history.failed. Without -apply it only lists them.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"time"

	"github.com/Gerpeirone/Car-Cruds/internal/devconfig"
	"github.com/Gerpeirone/Car-Cruds/services/customers/data"
	amqp "github.com/rabbitmq/amqp091-go"
)

func main() {
	os.Exit(run())
}

func run() int {
	envFile := flag.String("env", ".env", "archivo de configuración local; vacío para usar sólo el entorno")
	address := flag.String("rabbitmq", "127.0.0.1:55672", "host:puerto AMQP; arma la URL con RABBITMQ_PASSWORD si falta HISTORY_REPLAY_AMQP_URL")
	allowRemote := flag.Bool("allow-remote", false, "permite un broker que no sea de loopback")
	apply := flag.Bool("apply", false, "reprocesa los mensajes seleccionados; sin esta opción sólo los lista")
	limit := flag.Int("limit", 100, "máximo de mensajes inspeccionados (1-1000)")
	events := flag.String("event-id", "", "eventId a reprocesar, separados por coma; vacío selecciona todos los válidos")
	output := flag.String("output", "", "archivo JSON con el informe; obligatorio con -discard-invalid")
	discard := flag.Bool("discard-invalid", false, "con -apply, retira los mensajes fuera del contrato y guarda su contenido en -output")
	flag.Parse()
	if *envFile != "" {
		if err := devconfig.Load(*envFile); err != nil && !errors.Is(err, os.ErrNotExist) {
			fmt.Fprintln(os.Stderr, "configuración inválida:", err)
			return 2
		}
	}
	if *discard && (!*apply || *output == "") {
		fmt.Fprintln(os.Stderr, "-discard-invalid requiere -apply y -output")
		return 2
	}
	if *limit < 1 || *limit > 1000 {
		fmt.Fprintln(os.Stderr, "-limit debe estar entre 1 y 1000")
		return 2
	}
	brokerURL, err := brokerURL(*address, *allowRemote)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	selected := map[string]bool{}
	for _, id := range strings.Split(*events, ",") {
		if id = strings.TrimSpace(id); id != "" {
			selected[id] = true
		}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	connection, err := amqp.DialConfig(brokerURL, amqp.Config{Dial: amqp.DefaultDial(5 * time.Second)})
	if err != nil {
		fmt.Fprintln(os.Stderr, "no se pudo conectar con RabbitMQ")
		return 1
	}
	defer connection.Close()
	channel, err := connection.Channel()
	if err == nil {
		err = channel.Confirm(false)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "no se pudo abrir un canal confirmado")
		return 1
	}
	report, err := data.ReplayFailedHistory(ctx, channel, data.DefaultHistoryTopology(), data.ReplayOptions{Apply: *apply, Limit: *limit, EventIDs: selected, DiscardInvalid: *discard})
	mode := "inspección (sin cambios)"
	if *apply {
		mode = "reprocesamiento"
	}
	fmt.Printf("modo=%s fallidosAntes=%d inspeccionados=%d reprocesados=%d descartados=%d\n", mode, report.FailedBefore, report.Inspected, report.Replayed, report.Discarded)
	for _, item := range report.Items {
		fmt.Printf("%-13s eventId=%s reservationId=%s motivo=%s intentos=%d ultimoError=%s fallidoEn=%s reprocesos=%d\n", item.Action, dash(item.EventID), dash(item.ReservationID), item.Reason, item.Attempts, dash(item.LastError), dash(item.FailedAt), item.Replays)
	}
	if *output != "" {
		body, _ := json.MarshalIndent(map[string]any{"generatedAt": time.Now().UTC().Format(time.RFC3339), "apply": *apply, "report": report}, "", "  ")
		if writeErr := os.WriteFile(*output, append(body, '\n'), 0o600); writeErr != nil {
			fmt.Fprintln(os.Stderr, "no se pudo escribir el informe")
			return 1
		}
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "ejecución interrumpida; los mensajes no reprocesados permanecen en la cola de fallidos:", safeError(err))
		return 1
	}
	return 0
}

func brokerURL(address string, allowRemote bool) (string, error) {
	value := os.Getenv("HISTORY_REPLAY_AMQP_URL")
	if value == "" {
		password := os.Getenv("RABBITMQ_PASSWORD")
		if password == "" {
			return "", errors.New("falta RABBITMQ_PASSWORD (o HISTORY_REPLAY_AMQP_URL)")
		}
		value = (&url.URL{Scheme: "amqp", User: url.UserPassword("carcruds", password), Host: address, Path: "/"}).String()
	}
	u, err := url.Parse(value)
	if err != nil || (u.Scheme != "amqp" && u.Scheme != "amqps") || u.Host == "" {
		return "", errors.New("URL AMQP inválida")
	}
	ip := net.ParseIP(u.Hostname())
	if !allowRemote && u.Hostname() != "localhost" && (ip == nil || !ip.IsLoopback()) {
		return "", errors.New("sólo se admite un broker de loopback; usar -allow-remote de forma explícita")
	}
	return value, nil
}

// safeError avoids printing a URL with credentials.
func safeError(err error) string {
	var amqpErr *amqp.Error
	if errors.As(err, &amqpErr) {
		return fmt.Sprintf("AMQP %d %s", amqpErr.Code, amqpErr.Reason)
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return "tiempo agotado o cancelado"
	}
	return "error de broker"
}

func dash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}
