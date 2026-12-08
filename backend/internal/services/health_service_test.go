package services

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

type stubPinger struct {
	err error
}

func (s stubPinger) Ping(_ context.Context) error {
	return s.err
}

func TestHealthServiceCheck(t *testing.T) {
	svc := NewHealthService("test", "0.1.0")
	res := svc.Check(context.Background())

	if res.Status != "ok" {
		t.Errorf("expected status 'ok', got %q", res.Status)
	}
	if res.Service != "polvex-api" {
		t.Errorf("expected service 'polvex-api', got %q", res.Service)
	}
	if res.Environment != "test" {
		t.Errorf("expected environment 'test', got %q", res.Environment)
	}
	if res.Version != "0.1.0" {
		t.Errorf("expected version '0.1.0', got %q", res.Version)
	}
	if _, err := time.Parse(time.RFC3339, res.Timestamp); err != nil {
		t.Errorf("expected valid RFC3339 timestamp, got %q: %v", res.Timestamp, err)
	}
}

func TestHealthServiceReadyAllHealthy(t *testing.T) {
	svc := NewHealthServiceWithDependencies(
		"test",
		"0.1.0",
		2*time.Second,
		stubPinger{},
		stubPinger{},
	)

	res, ok := svc.Ready(context.Background())
	if !ok {
		t.Fatal("expected Ready to return true when dependencies are healthy")
	}
	if res.Status != "ready" {
		t.Errorf("expected status 'ready', got %q", res.Status)
	}
	if res.Checks.MongoDB.Status != "up" || res.Checks.Redis.Status != "up" {
		t.Errorf("expected both dependencies up, got %+v", res.Checks)
	}
}

func TestHealthServiceReadyDependencyUnavailable(t *testing.T) {
	svc := NewHealthServiceWithDependencies(
		"test",
		"0.1.0",
		2*time.Second,
		stubPinger{},
		stubPinger{err: errors.New("dial tcp 127.0.0.1:6379: connection refused")},
	)

	res, ok := svc.Ready(context.Background())
	if ok {
		t.Fatal("expected Ready to return false when redis is unavailable")
	}
	if res.Status != "not_ready" {
		t.Errorf("expected status 'not_ready', got %q", res.Status)
	}
	if res.Checks.MongoDB.Status != "up" {
		t.Errorf("expected mongodb status 'up', got %q", res.Checks.MongoDB.Status)
	}
	if res.Checks.Redis.Status != "down" || res.Checks.Redis.Error == "" {
		t.Errorf("expected redis status 'down' with error, got %+v", res.Checks.Redis)
	}
}

func TestHealthServiceReadySanitizesCredentials(t *testing.T) {
	svc := NewHealthServiceWithDependencies(
		"test",
		"0.1.0",
		2*time.Second,
		stubPinger{err: errors.New("connect mongodb://admin:supersecret@localhost:27017 failed")},
		stubPinger{},
	)

	res, ok := svc.Ready(context.Background())
	if ok {
		t.Fatal("expected Ready to return false")
	}
	if strings.Contains(res.Checks.MongoDB.Error, "supersecret") {
		t.Fatalf("expected credentials to be masked in error, got %q", res.Checks.MongoDB.Error)
	}
}
