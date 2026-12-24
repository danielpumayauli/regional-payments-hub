package persistence

import (
	"context"
	"errors"
	"fmt"

	"github.com/dpumayauli/regional-payments-hub/internal/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// UserRepository implements domain.UserRepository backed by PostgreSQL.
type UserRepository struct {
	pool *pgxpool.Pool
}

// NewUserRepository creates a PostgreSQL-backed UserRepository.
func NewUserRepository(pool *pgxpool.Pool) *UserRepository {
	return &UserRepository{pool: pool}
}

// List returns anonymized demo users with optional country filtering and pagination.
func (r *UserRepository) List(ctx context.Context, filter domain.ListUsersFilter) ([]domain.User, int, error) {
	var (
		total int
		rows  pgx.Rows
		err   error
	)

	if filter.Country != "" {
		if err = r.pool.QueryRow(ctx,
			`SELECT COUNT(*) FROM users WHERE country = $1`,
			string(filter.Country),
		).Scan(&total); err != nil {
			return nil, 0, fmt.Errorf("count users by country: %w", err)
		}

		rows, err = r.pool.Query(ctx,
			`SELECT id::text, full_name, email, country, created_at
			 FROM users
			 WHERE country = $1
			 ORDER BY created_at ASC, full_name ASC
			 LIMIT $2 OFFSET $3`,
			string(filter.Country), filter.Limit, filter.Offset,
		)
	} else {
		if err = r.pool.QueryRow(ctx, `SELECT COUNT(*) FROM users`).Scan(&total); err != nil {
			return nil, 0, fmt.Errorf("count users: %w", err)
		}

		rows, err = r.pool.Query(ctx,
			`SELECT id::text, full_name, email, country, created_at
			 FROM users
			 ORDER BY country ASC, full_name ASC
			 LIMIT $1 OFFSET $2`,
			filter.Limit, filter.Offset,
		)
	}
	if err != nil {
		return nil, 0, fmt.Errorf("query users: %w", err)
	}
	defer rows.Close()

	users := make([]domain.User, 0)
	for rows.Next() {
		var (
			u       domain.User
			country string
		)
		if err := rows.Scan(&u.ID, &u.FullName, &u.Email, &country, &u.CreatedAt); err != nil {
			return nil, 0, fmt.Errorf("scan user: %w", err)
		}
		u.Country = domain.Country(country)
		users = append(users, u)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate users: %w", err)
	}

	return users, total, nil
}

// GetByID fetches a single user by UUID.
func (r *UserRepository) GetByID(ctx context.Context, id string) (domain.User, error) {
	var (
		u       domain.User
		country string
	)
	err := r.pool.QueryRow(ctx,
		`SELECT id::text, full_name, email, country, created_at
		 FROM users
		 WHERE id = $1::uuid`,
		id,
	).Scan(&u.ID, &u.FullName, &u.Email, &country, &u.CreatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.User{}, domain.ErrNotFound
		}
		return domain.User{}, fmt.Errorf("get user by id: %w", err)
	}
	u.Country = domain.Country(country)
	return u, nil
}
