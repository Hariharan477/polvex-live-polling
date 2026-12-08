package services

import (
	"context"
	"time"

	"github.com/Hariharan477/polvex-live-polling/backend/internal/models"
)

const serviceName = "polvex-api"

// HealthService provides application health diagnostics.
type HealthService interface {
	Check(ctx context.Context) models.HealthResponse
}

type healthService struct {
	environment string
	version     string
}

// NewHealthService constructs a HealthService with runtime metadata.
func NewHealthService(environment, version string) HealthService {
	return &healthService{
		environment: environment,
		version:     version,
	}
}

func (s *healthService) Check(_ context.Context) models.HealthResponse {
	return models.HealthResponse{
		Status:      "ok",
		Service:     serviceName,
		Environment: s.environment,
		Timestamp:   time.Now().UTC().Format(time.RFC3339),
		Version:     s.version,
	}
}
