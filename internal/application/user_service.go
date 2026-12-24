package application

import (
	"context"
	"fmt"

	"github.com/dpumayauli/regional-payments-hub/internal/domain"
)

// UserService coordinates read operations for demo customers.
type UserService struct {
	repo domain.UserRepository
}

// NewUserService constructs a UserService.
func NewUserService(repo domain.UserRepository) *UserService {
	return &UserService{repo: repo}
}

// ListUsers validates filter/pagination bounds and returns matching anonymized users.
func (s *UserService) ListUsers(ctx context.Context, filter domain.ListUsersFilter) ([]domain.User, int, error) {
	if filter.Country != "" && !filter.Country.IsValid() {
		return nil, 0, fmt.Errorf("%w: %s (supported: MX, CO)", domain.ErrUnsupportedCountry, filter.Country)
	}
	if filter.Limit <= 0 {
		filter.Limit = 20
	}
	if filter.Limit > 100 {
		filter.Limit = 100
	}
	if filter.Offset < 0 {
		filter.Offset = 0
	}

	return s.repo.List(ctx, filter)
}
