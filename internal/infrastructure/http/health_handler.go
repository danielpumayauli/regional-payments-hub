package http

import (
	"context"
	"encoding/json"
	"net/http"
	"time"
)

// HealthChecker defines the readiness probe contract for dependencies.
type HealthChecker interface {
	Health(ctx context.Context) error
}

// HealthHandler serves GET /health for ALB and Docker health checks.
type HealthHandler struct {
	db          HealthChecker
	env         string
	gatewayMode string
}

// NewHealthHandler constructs a HealthHandler.
func NewHealthHandler(db HealthChecker, env, gatewayMode string) *HealthHandler {
	return &HealthHandler{
		db:          db,
		env:         env,
		gatewayMode: gatewayMode,
	}
}

type healthResponse struct {
	Status      string `json:"status"`
	Service     string `json:"service"`
	Environment string `json:"environment"`
	GatewayMode string `json:"gateway_mode"`
	Database    string `json:"database"`
	Timestamp   string `json:"timestamp"`
}

// Handle checks database readiness and returns 200 OK or 503 Service Unavailable.
func (h *HealthHandler) Handle(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()

	resp := healthResponse{
		Status:      "ok",
		Service:     "regional-payments-hub",
		Environment: h.env,
		GatewayMode: h.gatewayMode,
		Database:    "up",
		Timestamp:   time.Now().UTC().Format(time.RFC3339),
	}
	statusCode := http.StatusOK

	if err := h.db.Health(ctx); err != nil {
		resp.Status = "degraded"
		resp.Database = "down"
		statusCode = http.StatusServiceUnavailable
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	_ = json.NewEncoder(w).Encode(resp)
}
