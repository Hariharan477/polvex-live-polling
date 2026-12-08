package services

import (
	"context"
	"testing"
	"time"
)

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
