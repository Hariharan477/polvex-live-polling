package models

// HealthResponse represents the liveness payload returned by GET /api/v1/health.
type HealthResponse struct {
	Status      string `json:"status"`
	Service     string `json:"service"`
	Environment string `json:"environment"`
	Timestamp   string `json:"timestamp"`
	Version     string `json:"version"`
}

// DependencyStatus represents the connectivity status of a single backend dependency.
type DependencyStatus struct {
	Status    string `json:"status"`
	LatencyMs int64  `json:"latencyMs"`
	Error     string `json:"error,omitempty"`
}

// ReadinessChecks aggregates required infrastructure checks.
type ReadinessChecks struct {
	MongoDB DependencyStatus `json:"mongodb"`
	Redis   DependencyStatus `json:"redis"`
}

// ReadinessResponse represents the payload returned by GET /api/v1/ready.
type ReadinessResponse struct {
	Status      string          `json:"status"`
	Service     string          `json:"service"`
	Environment string          `json:"environment"`
	Timestamp   string          `json:"timestamp"`
	Version     string          `json:"version"`
	Checks      ReadinessChecks `json:"checks"`
}

// ErrorResponse represents a standard JSON error payload.
type ErrorResponse struct {
	Error      string `json:"error"`
	Message    string `json:"message"`
	StatusCode int    `json:"statusCode"`
}
