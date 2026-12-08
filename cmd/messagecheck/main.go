package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"github.com/Gerpeirone/Car-Cruds/internal/devconfig"
	"github.com/Gerpeirone/Car-Cruds/internal/platform"
	amqp "github.com/rabbitmq/amqp091-go"
	"net"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

var projectPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)

// brokerAddress returns the AMQP host:port. With -project it is read from the
// rabbitmq container of that Compose project, so the check cannot reach a
// broker of another stack; an explicit -rabbitmq must then match it.
func brokerAddress(project, explicit string, lookup func(project string) (string, error)) (string, error) {
	address := explicit
	if project != "" {
		if !projectPattern.MatchString(project) {
			return "", errors.New("nombre de proyecto inválido")
		}
		published, err := lookup(project)
		if err != nil {
			return "", err
		}
		if address != "" && address != published {
			return "", fmt.Errorf("-rabbitmq %s no pertenece al proyecto %s (%s)", address, project, published)
		}
		address = published
	}
	if address == "" {
		address = "127.0.0.1:55672"
	}
	host, _, err := net.SplitHostPort(address)
	ip := net.ParseIP(host)
	if err != nil || (host != "localhost" && (ip == nil || !ip.IsLoopback())) {
		return "", errors.New("sólo se admite un broker de loopback")
	}
	return address, nil
}

func dockerPublishedPort(project string) (string, error) {
	out, err := exec.Command("docker", "ps", "-q", "--filter", "label=com.docker.compose.project="+project, "--filter", "label=com.docker.compose.service=rabbitmq").Output()
	ids := strings.Fields(string(out))
	if err != nil || len(ids) != 1 {
		return "", fmt.Errorf("el proyecto %s no tiene un rabbitmq en ejecución", project)
	}
	out, err = exec.Command("docker", "port", ids[0], "5672/tcp").Output()
	lines := strings.Fields(string(out))
	if err != nil || len(lines) == 0 {
		return "", fmt.Errorf("rabbitmq del proyecto %s sin puerto publicado", project)
	}
	return lines[0], nil
}

func run() error {
	envFile := flag.String("env", ".env", "archivo local de configuración")
	project := flag.String("project", "", "proyecto Compose cuyo RabbitMQ se verifica; vacío usa -rabbitmq")
	explicit := flag.String("rabbitmq", "", "host:puerto AMQP de loopback (predeterminado 127.0.0.1:55672 de compose.yaml)")
	flag.Parse()
	if err := devconfig.Load(*envFile); err != nil {
		return err
	}
	address, err := brokerAddress(*project, *explicit, dockerPublishedPort)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var socket net.Conn
	brokerURL := (&url.URL{Scheme: "amqp", User: url.UserPassword("carcruds", os.Getenv("RABBITMQ_PASSWORD")), Host: address, Path: "/"}).String()
	conn, err := amqp.DialConfig(brokerURL, amqp.Config{Dial: func(network, addr string) (net.Conn, error) {
		c, e := amqp.DefaultDial(3*time.Second)(network, addr)
		socket = c
		return c, e
	}, Heartbeat: 10 * time.Second})
	if err != nil {
		return errors.New("broker local no disponible")
	}
	defer func() { socket.Close(); conn.Close() }()
	stop := context.AfterFunc(ctx, func() { socket.Close() })
	defer stop()
	socket.SetDeadline(time.Now().Add(3 * time.Second))
	ch, err := conn.Channel()
	if err != nil {
		return errors.New("canal no disponible")
	}
	const dead = "customers.rental-history.failed"
	before, err := ch.QueueInspect(dead)
	if err != nil {
		return errors.New("DLQ no declarada")
	}
	if before.Messages != 0 {
		return errors.New("DLQ contiene otros datos: ensayo no ejecutado")
	}
	if err = ch.Confirm(false); err != nil {
		return errors.New("confirmaciones no disponibles")
	}
	confirms := ch.NotifyPublish(make(chan amqp.Confirmation, 1))
	id := "smoke-malformed-" + platform.UUID()
	err = ch.PublishWithContext(ctx, "carcruds.events", "RentalCompleted.v1", true, false, amqp.Publishing{MessageId: id, ContentType: "application/json", DeliveryMode: amqp.Persistent, Body: []byte(`{"smokeMalformed":true}`)})
	if err != nil {
		return errors.New("publicación no completada")
	}
	select {
	case c := <-confirms:
		if !c.Ack {
			return errors.New("publicación no confirmada")
		}
	case <-ctx.Done():
		return errors.New("confirmación excedió el plazo")
	}
	for ctx.Err() == nil {
		socket.SetDeadline(time.Now().Add(3 * time.Second))
		delivery, found, e := ch.Get(dead, false)
		if e != nil {
			return errors.New("lectura de DLQ falló")
		}
		if found {
			if delivery.MessageId != id {
				delivery.Nack(false, true)
				return errors.New("mensaje ajeno conservado; ensayo no acreditado")
			}
			// Since the ADR-016 revision of 2026-12-07 the consumer classifies the message and publishes it
			// with its reason; earlier versions relied on broker dead-lettering.
			reason, mechanism := fmt.Sprint(delivery.Headers["x-carcruds-failure-reason"]), "consumer-classified"
			queue := "customers.rental-history"
			if delivery.Headers["x-carcruds-failure-reason"] == nil {
				reason, mechanism = fmt.Sprint(delivery.Headers["x-first-death-reason"]), "broker-dead-letter"
				queue = fmt.Sprint(delivery.Headers["x-first-death-queue"])
			}
			if (mechanism == "consumer-classified" && reason != "invalid_contract") || (mechanism == "broker-dead-letter" && (reason != "rejected" || queue != "customers.rental-history")) {
				delivery.Nack(false, true)
				return errors.New("origen de rechazo inesperado")
			}
			if err = delivery.Ack(false); err != nil {
				return errors.New("limpieza de fixture no confirmada")
			}
			return json.NewEncoder(os.Stdout).Encode(map[string]any{"verifiedAtUtc": time.Now().UTC().Format(time.RFC3339), "result": "PASS", "messageId": id, "routingKey": "RentalCompleted.v1", "sourceQueue": queue, "deadLetterQueue": dead, "reason": reason, "mechanism": mechanism, "broker": address, "project": *project, "beforeMessages": before.Messages, "malformedFixtureAcknowledgedAfterInspection": true, "unrelatedMessagesTouched": false, "scope": "Publicación real autenticada a broker local y rechazo por consumidor Clientes operativo"})
		}
		socket.SetDeadline(time.Time{})
		select {
		case <-time.After(100 * time.Millisecond):
		case <-ctx.Done():
		}
	}
	return errors.New("mensaje inválido no apareció en DLQ dentro del plazo")
}
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
