package http

import (
	"log/slog"
	"net/http"
)

// RouterDeps holds HTTP handler dependencies injected from main.go.
type RouterDeps struct {
	Logger         *slog.Logger
	HealthHandler  *HealthHandler
	UserHandler    *UserHandler
	PaymentHandler *PaymentHandler
	WebhookHandler *WebhookHandler
	SwaggerHandler *SwaggerHandler
}

// NewRouter builds the standard library Go 1.22+ ServeMux with all 5 API endpoints,
// Swagger UI documentation, and global middlewares.
func NewRouter(deps RouterDeps) http.Handler {
	mux := http.NewServeMux()

	// 1. Health check
	mux.HandleFunc("GET /health", deps.HealthHandler.Handle)

	// 2. Demo users directory
	if deps.UserHandler != nil {
		mux.HandleFunc("GET /api/v1/users", deps.UserHandler.List)
	}

	// 3 & 4. Regional payments lifecycle
	if deps.PaymentHandler != nil {
		mux.HandleFunc("POST /api/v1/payments", deps.PaymentHandler.Create)
		mux.HandleFunc("GET /api/v1/payments/{id}", deps.PaymentHandler.GetByID)
	}

	// 5. Signed payment gateway webhooks
	if deps.WebhookHandler != nil {
		mux.HandleFunc("POST /api/v1/webhooks/{provider}", deps.WebhookHandler.Handle)
	}

	// OpenAPI 3.0.3 & Swagger UI
	if deps.SwaggerHandler != nil {
		mux.HandleFunc("GET /swagger", deps.SwaggerHandler.Redirect)
		mux.HandleFunc("GET /swagger/", deps.SwaggerHandler.UI)
		mux.HandleFunc("GET /swagger/openapi.yaml", deps.SwaggerHandler.Spec)
	}

	var handler http.Handler = mux
	handler = WithLogging(deps.Logger)(handler)
	handler = WithRecovery(deps.Logger)(handler)
	handler = WithRequestID(handler)
	return handler
}
