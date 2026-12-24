package wompi_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/dpumayauli/regional-payments-hub/internal/config"
	"github.com/dpumayauli/regional-payments-hub/internal/domain"
	"github.com/dpumayauli/regional-payments-hub/internal/infrastructure/gateways/wompi"
)

func TestWompiMockChargeAndWebhookChecksum(t *testing.T) {
	const eventsSecret = "test_events_secret_co"
	client := wompi.NewClient(config.GatewayModeMock, config.WompiConfig{
		EventsSecret: eventsSecret,
	}, nil)

	charge, err := client.CreateCharge(context.Background(), domain.ChargeRequest{
		PaymentID:   "pay-5678",
		AmountCents: 12000000,
		Currency:    domain.CurrencyCOP,
		Description: "Demo CO charge",
	})
	if err != nil {
		t.Fatalf("CreateCharge failed: %v", err)
	}
	if !strings.HasPrefix(charge.ProviderTxID, "wmp_co_") {
		t.Fatalf("expected wmp_co_ prefix, got %q", charge.ProviderTxID)
	}

	props := []string{"transaction.id", "transaction.status", "transaction.amount_in_cents"}
	data := map[string]any{
		"transaction": map[string]any{
			"id":              charge.ProviderTxID,
			"status":          "APPROVED",
			"amount_in_cents": int64(12000000),
		},
	}
	const ts int64 = 1735000000

	checksum, err := wompi.ComputeChecksum(props, data, ts, eventsSecret)
	if err != nil {
		t.Fatalf("ComputeChecksum failed: %v", err)
	}

	payload, _ := json.Marshal(map[string]any{
		"event":     "transaction.updated",
		"timestamp": ts,
		"data":      data,
		"signature": map[string]any{
			"properties": props,
			"checksum":   checksum,
		},
	})

	headers := http.Header{}
	headers.Set(wompi.ChecksumHeader, checksum)

	ev, err := client.VerifyAndParseWebhook(headers, payload)
	if err != nil {
		t.Fatalf("VerifyAndParseWebhook failed: %v", err)
	}
	if ev.Status != domain.PaymentStatusApproved {
		t.Fatalf("expected APPROVED status, got %s", ev.Status)
	}
	if ev.ProviderTxID != charge.ProviderTxID {
		t.Fatalf("expected tx id %s, got %s", charge.ProviderTxID, ev.ProviderTxID)
	}

	// Reject tampered payload with wrong checksum
	badPayload, _ := json.Marshal(map[string]any{
		"event":     "transaction.updated",
		"timestamp": ts,
		"data":      data,
		"signature": map[string]any{
			"properties": props,
			"checksum":   "0000000000000000000000000000000000000000000000000000000000000000",
		},
	})
	if _, err := client.VerifyAndParseWebhook(http.Header{}, badPayload); !errors.Is(err, domain.ErrInvalidSignature) {
		t.Fatalf("expected ErrInvalidSignature, got %v", err)
	}
}
