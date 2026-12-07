package main

import (
	"errors"
	"testing"
)

func TestBrokerAddressFollowsProject(t *testing.T) {
	lookup := func(project string) (string, error) {
		if project == "cc-own-rentals" {
			return "127.0.0.1:60895", nil
		}
		return "", errors.New("sin rabbitmq")
	}
	if got, err := brokerAddress("", "", lookup); err != nil || got != "127.0.0.1:55672" {
		t.Fatalf("default: %s %v", got, err)
	}
	if got, err := brokerAddress("cc-own-rentals", "", lookup); err != nil || got != "127.0.0.1:60895" {
		t.Fatalf("project: %s %v", got, err)
	}
	if _, err := brokerAddress("cc-own-rentals", "127.0.0.1:55672", lookup); err == nil {
		t.Fatal("a port of another stack must be rejected")
	}
	if _, err := brokerAddress("car-cruds", "", lookup); err == nil {
		t.Fatal("a missing project must be rejected")
	}
	for _, bad := range []string{"Bad Name", "../x", "-x"} {
		if _, err := brokerAddress(bad, "", lookup); err == nil {
			t.Fatalf("%q must be rejected", bad)
		}
	}
	if _, err := brokerAddress("", "10.0.0.1:5672", lookup); err == nil {
		t.Fatal("remote broker must be rejected")
	}
}
