package application

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"

	"github.com/dpumayauli/regional-payments-hub/internal/domain"
)

var uuidRegex = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// CreatePaymentInput carries validated client input for POST /api/v1/payments.
type CreatePaymentInput struct {
	IdempotencyKey string
	UserID         string
	Country        domain.Country
	Currency       domain.Currency
	AmountCents    int64
	Description    string
}

// CreatePaymentResult wraps the resulting payment and whether it was replayed via Idempotency-Key.
type CreatePaymentResult struct {
	Payment          domain.Payment
	IdempotentReplay bool
}

// ProcessWebhookResult summarizes the outcome of an inbound gateway webhook.
type ProcessWebhookResult struct {
	PaymentID string               `json:"payment_id"`
	Provider  domain.Provider      `json:"provider"`
	EventType string               `json:"event_type"`
	Status    domain.PaymentStatus `json:"status"`
	Duplicate bool                 `json:"duplicate"`
}

// PaymentService orchestrates payment creation, status lookup, and webhook processing.
type PaymentService struct {
	payments domain.PaymentRepository
	users    domain.UserRepository
	registry domain.GatewayRegistry
}

// NewPaymentService constructs a PaymentService.
func NewPaymentService(
	payments domain.PaymentRepository,
	users domain.UserRepository,
	registry domain.GatewayRegistry,
) *PaymentService {
	return &PaymentService{
		payments: payments,
		users:    users,
		registry: registry,
	}
}

// CreatePayment validates inputs, enforces Idempotency-Key semantics, dispatches to
// Openpay (MX) or Wompi (CO), and persists the payment atomically.
func (s *PaymentService) CreatePayment(ctx context.Context, input CreatePaymentInput) (CreatePaymentResult, error) {
	input.IdempotencyKey = strings.TrimSpace(input.IdempotencyKey)
	input.UserID = strings.TrimSpace(input.UserID)
	input.Country = domain.Country(strings.ToUpper(strings.TrimSpace(string(input.Country))))
	input.Currency = domain.Currency(strings.ToUpper(strings.TrimSpace(string(input.Currency))))
	input.Description = strings.TrimSpace(input.Description)

	if input.IdempotencyKey == "" {
		return CreatePaymentResult{}, fmt.Errorf("%w: Idempotency-Key header is required", domain.ErrInvalidInput)
	}
	if !isValidUUID(input.UserID) {
		return CreatePaymentResult{}, fmt.Errorf("%w: user_id must be a valid UUID", domain.ErrInvalidInput)
	}
	if !input.Country.IsValid() {
		return CreatePaymentResult{}, fmt.Errorf("%w: %s (supported: MX, CO)", domain.ErrUnsupportedCountry, input.Country)
	}
	if input.Currency != input.Country.ExpectedCurrency() {
		return CreatePaymentResult{}, fmt.Errorf("%w: country %s requires currency %s", domain.ErrInvalidCurrencyForCountry, input.Country, input.Country.ExpectedCurrency())
	}
	if input.AmountCents <= 0 {
		return CreatePaymentResult{}, fmt.Errorf("%w: amount_cents must be greater than zero", domain.ErrInvalidInput)
	}

	reqHash := hashCreatePaymentRequest(input)

	existing, storedHash, found, err := s.payments.FindByIdempotencyKey(ctx, input.IdempotencyKey)
	if err != nil {
		return CreatePaymentResult{}, err
	}
	if found {
		if storedHash != reqHash {
			return CreatePaymentResult{}, domain.ErrIdempotencyConflict
		}
		return CreatePaymentResult{
			Payment:          existing,
			IdempotentReplay: true,
		}, nil
	}

	user, err := s.users.GetByID(ctx, input.UserID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return CreatePaymentResult{}, fmt.Errorf("%w: user %s does not exist", domain.ErrNotFound, input.UserID)
		}
		return CreatePaymentResult{}, err
	}

	gw, err := s.registry.ForCountry(input.Country)
	if err != nil {
		return CreatePaymentResult{}, err
	}

	paymentID := newUUIDv4()
	chargeResp, err := gw.CreateCharge(ctx, domain.ChargeRequest{
		PaymentID:   paymentID,
		User:        user,
		AmountCents: input.AmountCents,
		Currency:    input.Currency,
		Description: input.Description,
	})
	if err != nil {
		return CreatePaymentResult{}, err
	}

	payment := domain.Payment{
		ID:           paymentID,
		UserID:       user.ID,
		Country:      input.Country,
		Currency:     input.Currency,
		AmountCents:  input.AmountCents,
		Description:  input.Description,
		Provider:     gw.Provider(),
		ProviderTxID: chargeResp.ProviderTxID,
		Status:       chargeResp.Status,
		CheckoutURL:  chargeResp.CheckoutURL,
	}

	saved, err := s.payments.CreateWithIdempotency(ctx, payment, input.IdempotencyKey, reqHash)
	if err != nil {
		// Handle race condition where two identical requests arrived concurrently.
		if errors.Is(err, domain.ErrIdempotencyConflict) {
			replay, replayHash, ok, lookupErr := s.payments.FindByIdempotencyKey(ctx, input.IdempotencyKey)
			if lookupErr == nil && ok && replayHash == reqHash {
				return CreatePaymentResult{
					Payment:          replay,
					IdempotentReplay: true,
				}, nil
			}
		}
		return CreatePaymentResult{}, err
	}

	return CreatePaymentResult{
		Payment:          saved,
		IdempotentReplay: false,
	}, nil
}

// GetPayment retrieves a normalized payment and its webhook event history.
func (s *PaymentService) GetPayment(ctx context.Context, id string) (domain.Payment, error) {
	if !isValidUUID(id) {
		return domain.Payment{}, fmt.Errorf("%w: payment id must be a valid UUID", domain.ErrInvalidInput)
	}
	return s.payments.GetByID(ctx, id)
}

// ProcessWebhook verifies the provider signature/checksum, looks up the payment,
// and applies the status transition idempotently.
func (s *PaymentService) ProcessWebhook(
	ctx context.Context,
	provider domain.Provider,
	headers http.Header,
	rawBody []byte,
) (ProcessWebhookResult, error) {
	gw, err := s.registry.ForProvider(domain.Provider(strings.ToLower(string(provider))))
	if err != nil {
		return ProcessWebhookResult{}, err
	}

	ev, err := gw.VerifyAndParseWebhook(headers, rawBody)
	if err != nil {
		return ProcessWebhookResult{}, err
	}

	payment, err := s.payments.FindByProviderTxID(ctx, ev.Provider, ev.ProviderTxID)
	if err != nil {
		return ProcessWebhookResult{}, err
	}

	record := domain.PaymentEvent{
		ID:              newUUIDv4(),
		PaymentID:       payment.ID,
		Provider:        ev.Provider,
		ProviderEventID: ev.ProviderEventID,
		EventType:       ev.EventType,
		Payload:         ev.RawPayload,
	}

	duplicate, err := s.payments.RecordWebhookEventAndUpdateStatus(ctx, payment.ID, record, ev.Status)
	if err != nil {
		return ProcessWebhookResult{}, err
	}

	finalStatus := ev.Status
	if duplicate {
		finalStatus = payment.Status
	}

	return ProcessWebhookResult{
		PaymentID: payment.ID,
		Provider:  ev.Provider,
		EventType: ev.EventType,
		Status:    finalStatus,
		Duplicate: duplicate,
	}, nil
}

func hashCreatePaymentRequest(in CreatePaymentInput) string {
	canonical := fmt.Sprintf("%s|%s|%s|%d|%s", in.UserID, in.Country, in.Currency, in.AmountCents, in.Description)
	sum := sha256.Sum256([]byte(canonical))
	return hex.EncodeToString(sum[:])
}

func isValidUUID(s string) bool {
	return uuidRegex.MatchString(s)
}

func newUUIDv4() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = (b[6] & 0x0f) | 0x40 // Version 4
	b[8] = (b[8] & 0x3f) | 0x80 // Variant RFC 4122
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}
