package main

import (
	"strings"
	"testing"
)

func TestBrokerURLRequiresLoopbackUnlessAllowed(t *testing.T) {
	t.Setenv("HISTORY_REPLAY_AMQP_URL", "")
	t.Setenv("RABBITMQ_PASSWORD", "secreto-de-prueba")
	if got, err := brokerURL("127.0.0.1:55672", false); err != nil || !strings.HasPrefix(got, "amqp://carcruds:") {
		t.Fatalf("loopback: %v", err)
	}
	if _, err := brokerURL("10.0.0.5:5672", false); err == nil || strings.Contains(err.Error(), "secreto") {
		t.Fatalf("remote broker must be refused without exposing secrets: %v", err)
	}
	if _, err := brokerURL("10.0.0.5:5672", true); err != nil {
		t.Fatalf("explicit remote: %v", err)
	}
	t.Setenv("HISTORY_REPLAY_AMQP_URL", "http://127.0.0.1:55672/")
	if _, err := brokerURL("", false); err == nil {
		t.Fatal("non-AMQP URL must be refused")
	}
	t.Setenv("HISTORY_REPLAY_AMQP_URL", "")
	t.Setenv("RABBITMQ_PASSWORD", "")
	if _, err := brokerURL("127.0.0.1:55672", false); err == nil {
		t.Fatal("missing password must be reported")
	}
}
