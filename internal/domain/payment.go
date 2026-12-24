package domain

import (
	"encoding/json"
	"errors"
	"time"
)

// Currency represents ISO-4217 currencies supported per country.
type Currency string

const (
	CurrencyMXN Currency = "MXN"
	CurrencyCOP Currency = "COP"
)

// Provider identifies an integrated payment gateway.
type Provider string

const (
	ProviderOpenpay Provider = "openpay"
	ProviderWompi   Provider = "wompi"
)

// IsValid reports whether the provider identifier is recognized.
func (p Provider) IsValid() bool {
	return p == ProviderOpenpay || p == ProviderWompi
}

// PaymentStatus represents the normalized payment lifecycle independent of provider vocabulary.
type PaymentStatus string

const (
	PaymentStatusPending  PaymentStatus = "PENDING"
	PaymentStatusApproved PaymentStatus = "APPROVED"
	PaymentStatusDeclined PaymentStatus = "DECLINED"
	PaymentStatusError    PaymentStatus = "ERROR"
)

// Sentinel domain errors mapped cleanly to HTTP status codes.
var (
	ErrNotFound                   = errors.New("resource not found")
	ErrInvalidInput               = errors.New("invalid input")
	ErrUnsupportedCountry         = errors.New("unsupported country")
	ErrUnsupportedProvider        = errors.New("unsupported payment provider")
	ErrInvalidCurrencyForCountry  = errors.New("currency does not match country")
	ErrIdempotencyConflict        = errors.New("idempotency key reused with a different request payload")
	ErrInvalidSignature           = errors.New("invalid webhook signature")
	ErrDuplicateEvent             = errors.New("webhook event already processed")
	ErrGatewayFailure             = errors.New("payment gateway request failed")
)

// Payment is the normalized payment aggregate stored in PostgreSQL.
type Payment struct {
	ID           string         `json:"id"`
	UserID       string         `json:"user_id"`
	Country      Country        `json:"country"`
	Currency     Currency       `json:"currency"`
	AmountCents  int64          `json:"amount_cents"`
	Description  string         `json:"description"`
	Provider     Provider       `json:"provider"`
	ProviderTxID string         `json:"provider_tx_id"`
	Status       PaymentStatus  `json:"status"`
	CheckoutURL  string         `json:"checkout_url"`
	CreatedAt    time.Time      `json:"created_at"`
	UpdatedAt    time.Time      `json:"updated_at"`
	Events       []PaymentEvent `json:"events,omitempty"`
}

// PaymentEvent stores an immutable audit log of asynchronous webhook notifications.
type PaymentEvent struct {
	ID              string          `json:"id"`
	PaymentID       string          `json:"payment_id"`
	Provider        Provider        `json:"provider"`
	ProviderEventID string          `json:"provider_event_id"`
	EventType       string          `json:"event_type"`
	Payload         json.RawMessage `json:"payload"`
	ReceivedAt      time.Time       `json:"received_at"`
}

// ChargeRequest is the provider-agnostic input passed to a PaymentGateway adapter.
type ChargeRequest struct {
	PaymentID   string
	User        User
	AmountCents int64
	Currency    Currency
	Description string
}

// ChargeResponse is the normalized output returned by a PaymentGateway adapter.
type ChargeResponse struct {
	ProviderTxID string
	CheckoutURL  string
	Status       PaymentStatus
}

// WebhookEvent is the normalized representation extracted from a verified provider webhook.
type WebhookEvent struct {
	Provider        Provider
	ProviderEventID string
	ProviderTxID    string
	EventType       string
	Status          PaymentStatus
	RawPayload      json.RawMessage
}
