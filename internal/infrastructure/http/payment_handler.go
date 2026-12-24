package http

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/dpumayauli/regional-payments-hub/internal/application"
	"github.com/dpumayauli/regional-payments-hub/internal/domain"
)

// PaymentUseCase defines the application port consumed by PaymentHandler.
type PaymentUseCase interface {
	CreatePayment(ctx context.Context, input application.CreatePaymentInput) (application.CreatePaymentResult, error)
	GetPayment(ctx context.Context, id string) (domain.Payment, error)
}

// PaymentHandler handles POST /api/v1/payments and GET /api/v1/payments/{id}.
type PaymentHandler struct {
	service PaymentUseCase
	logger  *slog.Logger
}

// NewPaymentHandler constructs a PaymentHandler.
func NewPaymentHandler(service PaymentUseCase, logger *slog.Logger) *PaymentHandler {
	return &PaymentHandler{service: service, logger: logger}
}

type createPaymentRequest struct {
	UserID      string          `json:"user_id"`
	Country     domain.Country  `json:"country"`
	Currency    domain.Currency `json:"currency"`
	AmountCents int64           `json:"amount_cents"`
	Description string          `json:"description"`
}

// Create handles POST /api/v1/payments.
func (h *PaymentHandler) Create(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBodyBytes)
	defer r.Body.Close()

	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()

	var body createPaymentRequest
	if err := dec.Decode(&body); err != nil {
		writeError(w, r, http.StatusBadRequest, "invalid_json", "malformed or invalid JSON request body")
		return
	}

	result, err := h.service.CreatePayment(r.Context(), application.CreatePaymentInput{
		IdempotencyKey: r.Header.Get("Idempotency-Key"),
		UserID:         body.UserID,
		Country:        body.Country,
		Currency:       body.Currency,
		AmountCents:    body.AmountCents,
		Description:    body.Description,
	})
	if err != nil {
		handleDomainError(w, h.logger, r, err)
		return
	}

	statusCode := http.StatusCreated
	if result.IdempotentReplay {
		w.Header().Set("X-Idempotent-Replay", "true")
		statusCode = http.StatusOK
	}

	writeJSON(w, statusCode, result.Payment)
}

// GetByID handles GET /api/v1/payments/{id}.
func (h *PaymentHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	paymentID := r.PathValue("id")
	payment, err := h.service.GetPayment(r.Context(), paymentID)
	if err != nil {
		handleDomainError(w, h.logger, r, err)
		return
	}

	writeJSON(w, http.StatusOK, payment)
}
