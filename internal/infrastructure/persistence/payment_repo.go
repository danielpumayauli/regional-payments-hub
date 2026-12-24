package persistence

import (
	"context"
	"errors"
	"fmt"

	"github.com/dpumayauli/regional-payments-hub/internal/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PaymentRepository implements domain.PaymentRepository backed by PostgreSQL.
type PaymentRepository struct {
	pool *pgxpool.Pool
}

// NewPaymentRepository creates a PostgreSQL-backed PaymentRepository.
func NewPaymentRepository(pool *pgxpool.Pool) *PaymentRepository {
	return &PaymentRepository{pool: pool}
}

// FindByIdempotencyKey looks up a previously persisted payment by its Idempotency-Key.
func (r *PaymentRepository) FindByIdempotencyKey(ctx context.Context, key string) (domain.Payment, string, bool, error) {
	var (
		p           domain.Payment
		country     string
		currency    string
		provider    string
		status      string
		requestHash string
	)

	err := r.pool.QueryRow(ctx,
		`SELECT p.id::text, p.user_id::text, p.country, p.currency, p.amount_cents,
		        p.description, p.provider, COALESCE(p.provider_tx_id, ''), p.status,
		        p.checkout_url, p.created_at, p.updated_at, ik.request_hash
		 FROM idempotency_keys ik
		 JOIN payments p ON p.id = ik.payment_id
		 WHERE ik.key = $1`,
		key,
	).Scan(
		&p.ID, &p.UserID, &country, &currency, &p.AmountCents,
		&p.Description, &provider, &p.ProviderTxID, &status,
		&p.CheckoutURL, &p.CreatedAt, &p.UpdatedAt, &requestHash,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Payment{}, "", false, nil
		}
		return domain.Payment{}, "", false, fmt.Errorf("find by idempotency key: %w", err)
	}

	p.Country = domain.Country(country)
	p.Currency = domain.Currency(currency)
	p.Provider = domain.Provider(provider)
	p.Status = domain.PaymentStatus(status)
	return p, requestHash, true, nil
}

// CreateWithIdempotency atomically persists the payment and its idempotency record.
func (r *PaymentRepository) CreateWithIdempotency(
	ctx context.Context,
	payment domain.Payment,
	idempotencyKey string,
	requestHash string,
) (domain.Payment, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return domain.Payment{}, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	err = tx.QueryRow(ctx,
		`INSERT INTO payments (
			id, user_id, country, currency, amount_cents, description,
			provider, provider_tx_id, status, checkout_url
		) VALUES (
			$1::uuid, $2::uuid, $3, $4, $5, $6,
			$7, $8, $9, $10
		)
		RETURNING created_at, updated_at`,
		payment.ID,
		payment.UserID,
		string(payment.Country),
		string(payment.Currency),
		payment.AmountCents,
		payment.Description,
		string(payment.Provider),
		payment.ProviderTxID,
		string(payment.Status),
		payment.CheckoutURL,
	).Scan(&payment.CreatedAt, &payment.UpdatedAt)
	if err != nil {
		return domain.Payment{}, fmt.Errorf("insert payment: %w", err)
	}

	_, err = tx.Exec(ctx,
		`INSERT INTO idempotency_keys (key, payment_id, request_hash)
		 VALUES ($1, $2::uuid, $3)`,
		idempotencyKey, payment.ID, requestHash,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return domain.Payment{}, domain.ErrIdempotencyConflict
		}
		return domain.Payment{}, fmt.Errorf("insert idempotency key: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return domain.Payment{}, fmt.Errorf("commit payment tx: %w", err)
	}

	return payment, nil
}

// GetByID returns a payment together with its chronological webhook event log.
func (r *PaymentRepository) GetByID(ctx context.Context, id string) (domain.Payment, error) {
	var (
		p        domain.Payment
		country  string
		currency string
		provider string
		status   string
	)

	err := r.pool.QueryRow(ctx,
		`SELECT id::text, user_id::text, country, currency, amount_cents,
		        description, provider, COALESCE(provider_tx_id, ''), status,
		        checkout_url, created_at, updated_at
		 FROM payments
		 WHERE id = $1::uuid`,
		id,
	).Scan(
		&p.ID, &p.UserID, &country, &currency, &p.AmountCents,
		&p.Description, &provider, &p.ProviderTxID, &status,
		&p.CheckoutURL, &p.CreatedAt, &p.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Payment{}, domain.ErrNotFound
		}
		return domain.Payment{}, fmt.Errorf("get payment by id: %w", err)
	}

	p.Country = domain.Country(country)
	p.Currency = domain.Currency(currency)
	p.Provider = domain.Provider(provider)
	p.Status = domain.PaymentStatus(status)

	events, err := r.listEvents(ctx, p.ID)
	if err != nil {
		return domain.Payment{}, err
	}
	p.Events = events

	return p, nil
}

// FindByProviderTxID looks up a payment using the external gateway transaction ID.
func (r *PaymentRepository) FindByProviderTxID(
	ctx context.Context,
	provider domain.Provider,
	providerTxID string,
) (domain.Payment, error) {
	var (
		p        domain.Payment
		country  string
		currency string
		prov     string
		status   string
	)

	err := r.pool.QueryRow(ctx,
		`SELECT id::text, user_id::text, country, currency, amount_cents,
		        description, provider, COALESCE(provider_tx_id, ''), status,
		        checkout_url, created_at, updated_at
		 FROM payments
		 WHERE provider = $1 AND provider_tx_id = $2`,
		string(provider), providerTxID,
	).Scan(
		&p.ID, &p.UserID, &country, &currency, &p.AmountCents,
		&p.Description, &prov, &p.ProviderTxID, &status,
		&p.CheckoutURL, &p.CreatedAt, &p.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Payment{}, domain.ErrNotFound
		}
		return domain.Payment{}, fmt.Errorf("find payment by provider tx id: %w", err)
	}

	p.Country = domain.Country(country)
	p.Currency = domain.Currency(currency)
	p.Provider = domain.Provider(prov)
	p.Status = domain.PaymentStatus(status)
	return p, nil
}

// RecordWebhookEventAndUpdateStatus enforces idempotent webhook ingestion using the
// UNIQUE(provider, provider_event_id) constraint and updates the payment status atomically.
func (r *PaymentRepository) RecordWebhookEventAndUpdateStatus(
	ctx context.Context,
	paymentID string,
	event domain.PaymentEvent,
	newStatus domain.PaymentStatus,
) (bool, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return false, fmt.Errorf("begin webhook tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	tag, err := tx.Exec(ctx,
		`INSERT INTO payment_events (
			id, payment_id, provider, provider_event_id, event_type, payload
		) VALUES (
			$1::uuid, $2::uuid, $3, $4, $5, $6::jsonb
		)
		ON CONFLICT (provider, provider_event_id) DO NOTHING`,
		event.ID,
		paymentID,
		string(event.Provider),
		event.ProviderEventID,
		event.EventType,
		event.Payload,
	)
	if err != nil {
		return false, fmt.Errorf("insert payment event: %w", err)
	}

	if tag.RowsAffected() == 0 {
		// Duplicate webhook delivery: commit/rollback cleanly and report duplicate.
		return true, nil
	}

	_, err = tx.Exec(ctx,
		`UPDATE payments
		 SET status = $1, updated_at = NOW()
		 WHERE id = $2::uuid`,
		string(newStatus), paymentID,
	)
	if err != nil {
		return false, fmt.Errorf("update payment status: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return false, fmt.Errorf("commit webhook tx: %w", err)
	}

	return false, nil
}

func (r *PaymentRepository) listEvents(ctx context.Context, paymentID string) ([]domain.PaymentEvent, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT id::text, payment_id::text, provider, provider_event_id, event_type, payload, received_at
		 FROM payment_events
		 WHERE payment_id = $1::uuid
		 ORDER BY received_at ASC`,
		paymentID,
	)
	if err != nil {
		return nil, fmt.Errorf("query payment events: %w", err)
	}
	defer rows.Close()

	events := make([]domain.PaymentEvent, 0)
	for rows.Next() {
		var (
			ev   domain.PaymentEvent
			prov string
		)
		if err := rows.Scan(
			&ev.ID, &ev.PaymentID, &prov, &ev.ProviderEventID,
			&ev.EventType, &ev.Payload, &ev.ReceivedAt,
		); err != nil {
			return nil, fmt.Errorf("scan payment event: %w", err)
		}
		ev.Provider = domain.Provider(prov)
		events = append(events, ev)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate payment events: %w", err)
	}

	return events, nil
}
