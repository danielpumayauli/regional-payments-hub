package domain

import (
	"context"
	"net/http"
)

// PaymentGateway is the hexagonal port implemented by Openpay (MX) and Wompi (CO).
type PaymentGateway interface {
	Provider() Provider
	Country() Country
	CreateCharge(ctx context.Context, req ChargeRequest) (ChargeResponse, error)
	VerifyAndParseWebhook(headers http.Header, rawBody []byte) (WebhookEvent, error)
}

// GatewayRegistry resolves the concrete PaymentGateway by country or provider name.
type GatewayRegistry interface {
	ForCountry(country Country) (PaymentGateway, error)
	ForProvider(provider Provider) (PaymentGateway, error)
}

// UserRepository defines read operations for demo customer accounts.
type UserRepository interface {
	List(ctx context.Context, filter ListUsersFilter) ([]User, int, error)
	GetByID(ctx context.Context, id string) (User, error)
}

// PaymentRepository defines transactional persistence for payments, idempotency, and webhook events.
type PaymentRepository interface {
	FindByIdempotencyKey(ctx context.Context, key string) (payment Payment, requestHash string, found bool, err error)
	CreateWithIdempotency(ctx context.Context, payment Payment, idempotencyKey, requestHash string) (Payment, error)
	GetByID(ctx context.Context, id string) (Payment, error)
	FindByProviderTxID(ctx context.Context, provider Provider, providerTxID string) (Payment, error)
	RecordWebhookEventAndUpdateStatus(ctx context.Context, paymentID string, event PaymentEvent, newStatus PaymentStatus) (duplicate bool, err error)
}
