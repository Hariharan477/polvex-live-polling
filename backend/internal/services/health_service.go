package services

import (
	"context"
	"regexp"
	"sync"
	"time"

	"github.com/Hariharan477/polvex-live-polling/backend/internal/models"
)

const (
	serviceName             = "polvex-api"
	defaultReadinessTimeout = 3 * time.Second
)

var uriCredentialsPattern = regexp.MustCompile(`://[^/@\s]+@`)

// Pinger represents any infrastructure dependency capable of verifying connectivity.
type Pinger interface {
	Ping(ctx context.Context) error
}

// HealthService provides liveness and dependency readiness diagnostics.
type HealthService interface {
	Check(ctx context.Context) models.HealthResponse
	Ready(ctx context.Context) (models.ReadinessResponse, bool)
}

type healthService struct {
	environment      string
	version          string
	readinessTimeout time.Duration
	mongoPinger      Pinger
	redisPinger      Pinger
}

// NewHealthService constructs a HealthService for liveness checks.
func NewHealthService(environment, version string) HealthService {
	return &healthService{
		environment:      environment,
		version:          version,
		readinessTimeout: defaultReadinessTimeout,
	}
}

// NewHealthServiceWithDependencies constructs a HealthService with MongoDB and Redis readiness checks.
func NewHealthServiceWithDependencies(
	environment string,
	version string,
	readinessTimeout time.Duration,
	mongoPinger Pinger,
	redisPinger Pinger,
) HealthService {
	if readinessTimeout <= 0 {
		readinessTimeout = defaultReadinessTimeout
	}
	return &healthService{
		environment:      environment,
		version:          version,
		readinessTimeout: readinessTimeout,
		mongoPinger:      mongoPinger,
		redisPinger:      redisPinger,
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

func (s *healthService) Ready(ctx context.Context) (models.ReadinessResponse, bool) {
	checkCtx, cancel := context.WithTimeout(ctx, s.readinessTimeout)
	defer cancel()

	var (
		mongoStatus models.DependencyStatus
		redisStatus models.DependencyStatus
		wg          sync.WaitGroup
	)

	wg.Add(2)
	go func() {
		defer wg.Done()
		mongoStatus = checkDependency(checkCtx, s.mongoPinger, "mongodb")
	}()
	go func() {
		defer wg.Done()
		redisStatus = checkDependency(checkCtx, s.redisPinger, "redis")
	}()
	wg.Wait()

	isReady := mongoStatus.Status == "up" && redisStatus.Status == "up"
	overallStatus := "ready"
	if !isReady {
		overallStatus = "not_ready"
	}

	return models.ReadinessResponse{
		Status:      overallStatus,
		Service:     serviceName,
		Environment: s.environment,
		Timestamp:   time.Now().UTC().Format(time.RFC3339),
		Version:     s.version,
		Checks: models.ReadinessChecks{
			MongoDB: mongoStatus,
			Redis:   redisStatus,
		},
	}, isReady
}

func checkDependency(ctx context.Context, pinger Pinger, name string) models.DependencyStatus {
	if pinger == nil {
		return models.DependencyStatus{
			Status:    "down",
			LatencyMs: 0,
			Error:     name + " dependency is not configured",
		}
	}

	start := time.Now()
	err := pinger.Ping(ctx)
	latencyMs := time.Since(start).Milliseconds()
	if err != nil {
		return models.DependencyStatus{
			Status:    "down",
			LatencyMs: latencyMs,
			Error:     sanitizeError(err.Error()),
		}
	}

	return models.DependencyStatus{
		Status:    "up",
		LatencyMs: latencyMs,
	}
}

func sanitizeError(msg string) string {
	return uriCredentialsPattern.ReplaceAllString(msg, "://***:***@")
}
