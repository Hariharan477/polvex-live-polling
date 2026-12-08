package models

// HealthResponse represents the payload returned by GET /api/v1/health.
type HealthResponse struct {
	Status      string `json:"status"`
	Service     string `json:"service"`
	Environment string `json:"environment"`
	Timestamp   string `json:"timestamp"`
	Version     string `json:"version"`
}

// ErrorResponse represents a standard JSON error payload.
type ErrorResponse struct {
	Error      string `json:"error"`
	Message    string `json:"message"`
	StatusCode int    `json:"statusCode"`
}
