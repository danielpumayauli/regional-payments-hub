package http

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/dpumayauli/regional-payments-hub/internal/domain"
)

// UserLister defines the application port consumed by UserHandler.
type UserLister interface {
	ListUsers(ctx context.Context, filter domain.ListUsersFilter) ([]domain.User, int, error)
}

// UserHandler handles GET /api/v1/users.
type UserHandler struct {
	service UserLister
	logger  *slog.Logger
}

// NewUserHandler constructs a UserHandler.
func NewUserHandler(service UserLister, logger *slog.Logger) *UserHandler {
	return &UserHandler{service: service, logger: logger}
}

type listUsersResponse struct {
	Data   []domain.User `json:"data"`
	Total  int           `json:"total"`
	Limit  int           `json:"limit"`
	Offset int           `json:"offset"`
}

// List returns anonymized demo users with optional ?country=MX|CO, ?limit=, and ?offset=.
func (h *UserHandler) List(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()

	limit := 20
	if raw := strings.TrimSpace(q.Get("limit")); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v <= 0 {
			writeError(w, r, http.StatusBadRequest, "invalid_input", "limit must be a positive integer")
			return
		}
		limit = v
	}

	offset := 0
	if raw := strings.TrimSpace(q.Get("offset")); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 0 {
			writeError(w, r, http.StatusBadRequest, "invalid_input", "offset must be a non-negative integer")
			return
		}
		offset = v
	}

	country := domain.Country(strings.ToUpper(strings.TrimSpace(q.Get("country"))))
	filter := domain.ListUsersFilter{
		Country: country,
		Limit:   limit,
		Offset:  offset,
	}

	users, total, err := h.service.ListUsers(r.Context(), filter)
	if err != nil {
		handleDomainError(w, h.logger, r, err)
		return
	}

	if limit > 100 {
		limit = 100
	}

	writeJSON(w, http.StatusOK, listUsersResponse{
		Data:   users,
		Total:  total,
		Limit:  limit,
		Offset: offset,
	})
}
