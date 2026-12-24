package http

import (
	"context"
	"io"
	"log/slog"
	"net/http"

	"github.com/dpumayauli/regional-payments-hub/internal/application"
	"github.com/dpumayauli/regional-payments-hub/internal/domain"
)

// WebhookProcessor defines the application port consumed by WebhookHandler.
type WebhookProcessor interface {
	ProcessWebhook(ctx context.Context, provider domain.Provider, headers http.Header, rawBody []byte) (application.ProcessWebhookResult, error)
}

// WebhookHandler handles POST /api/v1/webhooks/{provider}.
type WebhookHandler struct {
	service WebhookProcessor
	logger  *slog.Logger
}

// NewWebhookHandler constructs a WebhookHandler.
func NewWebhookHandler(service WebhookProcessor, logger *slog.Logger) *WebhookHandler {
	return &WebhookHandler{service: service, logger: logger}
}

// Handle verifies the provider webhook signature and updates payment status idempotently.
func (h *WebhookHandler) Handle(w http.ResponseWriter, r *http.Request) {
	provider := domain.Provider(r.PathValue("provider"))

	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBodyBytes)
	defer r.Body.Close()

	rawBody, err := io.ReadAll(r.Body)
	if err != nil {
		writeError(w, r, http.StatusBadRequest, "invalid_body", "unable to read webhook payload")
		return
	}

	result, err := h.service.ProcessWebhook(r.Context(), provider, r.Header, rawBody)
	if err != nil {
		handleDomainError(w, h.logger, r, err)
		return
	}

	writeJSON(w, http.StatusOK, result)
}
