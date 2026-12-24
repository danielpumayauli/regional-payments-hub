package http

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/dpumayauli/regional-payments-hub/internal/domain"
)

const maxRequestBodyBytes = 1 << 20 // 1 MiB

type errorResponse struct {
	Error     string `json:"error"`
	Message   string `json:"message"`
	RequestID string `json:"request_id,omitempty"`
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, r *http.Request, status int, code, message string) {
	writeJSON(w, status, errorResponse{
		Error:     code,
		Message:   message,
		RequestID: RequestIDFromContext(r.Context()),
	})
}

func handleDomainError(w http.ResponseWriter, logger *slog.Logger, r *http.Request, err error) {
	switch {
	case errors.Is(err, domain.ErrInvalidInput):
		writeError(w, r, http.StatusBadRequest, "invalid_input", err.Error())
	case errors.Is(err, domain.ErrUnsupportedCountry):
		writeError(w, r, http.StatusBadRequest, "unsupported_country", err.Error())
	case errors.Is(err, domain.ErrUnsupportedProvider):
		writeError(w, r, http.StatusBadRequest, "unsupported_provider", err.Error())
	case errors.Is(err, domain.ErrInvalidCurrencyForCountry):
		writeError(w, r, http.StatusBadRequest, "currency_mismatch", err.Error())
	case errors.Is(err, domain.ErrInvalidSignature):
		writeError(w, r, http.StatusUnauthorized, "invalid_signature", err.Error())
	case errors.Is(err, domain.ErrNotFound):
		writeError(w, r, http.StatusNotFound, "not_found", err.Error())
	case errors.Is(err, domain.ErrIdempotencyConflict):
		writeError(w, r, http.StatusConflict, "idempotency_conflict", err.Error())
	case errors.Is(err, domain.ErrGatewayFailure):
		logger.Error("upstream_gateway_error",
			"request_id", RequestIDFromContext(r.Context()),
			"error", err,
		)
		writeError(w, r, http.StatusBadGateway, "gateway_error", "upstream payment gateway failed")
	default:
		logger.Error("unexpected_handler_error",
			"request_id", RequestIDFromContext(r.Context()),
			"error", err,
		)
		writeError(w, r, http.StatusInternalServerError, "internal_server_error", "unexpected server error")
	}
}
