package application_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/dpumayauli/regional-payments-hub/internal/application"
	"github.com/dpumayauli/regional-payments-hub/internal/config"
	"github.com/dpumayauli/regional-payments-hub/internal/domain"
	"github.com/dpumayauli/regional-payments-hub/internal/infrastructure/gateways"
	"github.com/dpumayauli/regional-payments-hub/internal/infrastructure/gateways/openpay"
	"github.com/dpumayauli/regional-payments-hub/internal/infrastructure/gateways/wompi"
)

type memUserRepo struct {
	users map[string]domain.User
}

func (m *memUserRepo) List(_ context.Context, _ domain.ListUsersFilter) ([]domain.User, int, error) {
	out := make([]domain.User, 0, len(m.users))
	for _, u := range m.users {
		out = append(out, u)
	}
	return out, len(out), nil
}

func (m *memUserRepo) GetByID(_ context.Context, id string) (domain.User, error) {
	u, ok := m.users[id]
	if !ok {
		return domain.User{}, domain.ErrNotFound
	}
	return u, nil
}

type memPaymentRepo struct {
	byID          map[string]domain.Payment
	byIdemKey     map[string]struct{ id, hash string }
	processedEvts map[string]bool
}

func newMemPaymentRepo() *memPaymentRepo {
	return &memPaymentRepo{
		byID:          map[string]domain.Payment{},
		byIdemKey:     map[string]struct{ id, hash string }{},
		processedEvts: map[string]bool{},
	}
}

func (m *memPaymentRepo) FindByIdempotencyKey(_ context.Context, key string) (domain.Payment, string, bool, error) {
	rec, ok := m.byIdemKey[key]
	if !ok {
		return domain.Payment{}, "", false, nil
	}
	return m.byID[rec.id], rec.hash, true, nil
}

func (m *memPaymentRepo) CreateWithIdempotency(_ context.Context, p domain.Payment, key, hash string) (domain.Payment, error) {
	if _, exists := m.byIdemKey[key]; exists {
		return domain.Payment{}, domain.ErrIdempotencyConflict
	}
	now := time.Now().UTC()
	p.CreatedAt = now
	p.UpdatedAt = now
	m.byID[p.ID] = p
	m.byIdemKey[key] = struct{ id, hash string }{id: p.ID, hash: hash}
	return p, nil
}

func (m *memPaymentRepo) GetByID(_ context.Context, id string) (domain.Payment, error) {
	p, ok := m.byID[id]
	if !ok {
		return domain.Payment{}, domain.ErrNotFound
	}
	return p, nil
}

func (m *memPaymentRepo) FindByProviderTxID(_ context.Context, provider domain.Provider, txID string) (domain.Payment, error) {
	for _, p := range m.byID {
		if p.Provider == provider && p.ProviderTxID == txID {
			return p, nil
		}
	}
	return domain.Payment{}, domain.ErrNotFound
}

func (m *memPaymentRepo) RecordWebhookEventAndUpdateStatus(
	_ context.Context,
	paymentID string,
	ev domain.PaymentEvent,
	newStatus domain.PaymentStatus,
) (bool, error) {
	dedupKey := string(ev.Provider) + ":" + ev.ProviderEventID
	if m.processedEvts[dedupKey] {
		return true, nil
	}
	m.processedEvts[dedupKey] = true
	p := m.byID[paymentID]
	p.Status = newStatus
	p.Events = append(p.Events, ev)
	m.byID[paymentID] = p
	return false, nil
}

func TestPaymentServiceLifecycle(t *testing.T) {
	const (
		mxUserID       = "11111111-1111-4111-8111-111111111101"
		coUserID       = "22222222-2222-4222-8222-222222222201"
		openpaySecret  = "whsec_mock_openpay"
		wompiSecret    = "test_events_mock_wompi"
	)

	users := &memUserRepo{users: map[string]domain.User{
		mxUserID: {ID: mxUserID, FullName: "Ana Morales", Email: "ana@example.mx", Country: domain.CountryMX},
		coUserID: {ID: coUserID, FullName: "Laura Restrepo", Email: "laura@example.co", Country: domain.CountryCO},
	}}
	payments := newMemPaymentRepo()
	reg := gateways.NewRegistry(
		openpay.NewClient(config.GatewayModeMock, config.OpenpayConfig{WebhookSecret: openpaySecret}, nil),
		wompi.NewClient(config.GatewayModeMock, config.WompiConfig{EventsSecret: wompiSecret}, nil),
	)

	svc := application.NewPaymentService(payments, users, reg)
	ctx := context.Background()

	// 1. Create MX payment (Openpay)
	mxIn := application.CreatePaymentInput{
		IdempotencyKey: "idem-mx-1",
		UserID:         mxUserID,
		Country:        domain.CountryMX,
		Currency:       domain.CurrencyMXN,
		AmountCents:    49900,
		Description:    "Order MX",
	}
	res1, err := svc.CreatePayment(ctx, mxIn)
	if err != nil {
		t.Fatalf("CreatePayment MX failed: %v", err)
	}
	if res1.IdempotentReplay || res1.Payment.Provider != domain.ProviderOpenpay {
		t.Fatalf("unexpected MX payment result: %+v", res1)
	}

	// 2. Idempotent replay returns original payment
	resReplay, err := svc.CreatePayment(ctx, mxIn)
	if err != nil {
		t.Fatalf("Idempotent replay failed: %v", err)
	}
	if !resReplay.IdempotentReplay || resReplay.Payment.ID != res1.Payment.ID {
		t.Fatalf("expected idempotent replay with same payment id")
	}

	// 3. Reusing key with different amount returns ErrIdempotencyConflict
	conflictIn := mxIn
	conflictIn.AmountCents = 99900
	if _, err := svc.CreatePayment(ctx, conflictIn); !errors.Is(err, domain.ErrIdempotencyConflict) {
		t.Fatalf("expected ErrIdempotencyConflict, got %v", err)
	}

	// 4. Currency/country mismatch rejected
	if _, err := svc.CreatePayment(ctx, application.CreatePaymentInput{
		IdempotencyKey: "idem-bad-currency",
		UserID:         mxUserID,
		Country:        domain.CountryMX,
		Currency:       domain.CurrencyCOP,
		AmountCents:    1000,
	}); !errors.Is(err, domain.ErrInvalidCurrencyForCountry) {
		t.Fatalf("expected ErrInvalidCurrencyForCountry, got %v", err)
	}

	// 5. Openpay webhook updates status to APPROVED and deduplicates replay
	opBody := []byte(`{"id":"evt_op_1","type":"charge.succeeded","transaction":{"id":"` + res1.Payment.ProviderTxID + `","status":"completed"}}`)
	opHeaders := http.Header{}
	opHeaders.Set(openpay.SignatureHeader, openpay.SignPayload(opBody, openpaySecret))

	whRes, err := svc.ProcessWebhook(ctx, domain.ProviderOpenpay, opHeaders, opBody)
	if err != nil {
		t.Fatalf("ProcessWebhook openpay failed: %v", err)
	}
	if whRes.Duplicate || whRes.Status != domain.PaymentStatusApproved {
		t.Fatalf("unexpected webhook result: %+v", whRes)
	}

	whDup, err := svc.ProcessWebhook(ctx, domain.ProviderOpenpay, opHeaders, opBody)
	if err != nil {
		t.Fatalf("Duplicate webhook failed: %v", err)
	}
	if !whDup.Duplicate {
		t.Fatalf("expected duplicate=true on second webhook delivery")
	}

	// 6. Create CO payment (Wompi) + valid SHA-256 webhook
	coRes, err := svc.CreatePayment(ctx, application.CreatePaymentInput{
		IdempotencyKey: "idem-co-1",
		UserID:         coUserID,
		Country:        domain.CountryCO,
		Currency:       domain.CurrencyCOP,
		AmountCents:    12000000,
		Description:    "Order CO",
	})
	if err != nil {
		t.Fatalf("CreatePayment CO failed: %v", err)
	}
	if coRes.Payment.Provider != domain.ProviderWompi {
		t.Fatalf("expected wompi provider, got %s", coRes.Payment.Provider)
	}

	props := []string{"transaction.id", "transaction.status", "transaction.amount_in_cents"}
	data := map[string]any{
		"transaction": map[string]any{
			"id":              coRes.Payment.ProviderTxID,
			"status":          "APPROVED",
			"amount_in_cents": int64(12000000),
		},
	}
	const ts int64 = 1735000000
	checksum, _ := wompi.ComputeChecksum(props, data, ts, wompiSecret)
	wompiBody, _ := json.Marshal(map[string]any{
		"event":     "transaction.updated",
		"timestamp": ts,
		"data":      data,
		"signature": map[string]any{
			"properties": props,
			"checksum":   checksum,
		},
	})

	coWhRes, err := svc.ProcessWebhook(ctx, domain.ProviderWompi, http.Header{}, wompiBody)
	if err != nil {
		t.Fatalf("ProcessWebhook wompi failed: %v", err)
	}
	if coWhRes.Status != domain.PaymentStatusApproved {
		t.Fatalf("expected CO payment APPROVED, got %s", coWhRes.Status)
	}
}
