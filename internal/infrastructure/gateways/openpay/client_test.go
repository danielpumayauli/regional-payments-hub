package openpay_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/dpumayauli/regional-payments-hub/internal/config"
	"github.com/dpumayauli/regional-payments-hub/internal/domain"
	"github.com/dpumayauli/regional-payments-hub/internal/infrastructure/gateways/openpay"
)

func TestOpenpayMockChargeAndWebhook(t *testing.T) {
	const secret = "whsec_test_openpay"
	client := openpay.NewClient(config.GatewayModeMock, config.OpenpayConfig{
		WebhookSecret: secret,
	}, nil)

	charge, err := client.CreateCharge(context.Background(), domain.ChargeRequest{
		PaymentID:   "pay-1234",
		AmountCents: 49900,
		Currency:    domain.CurrencyMXN,
		Description: "Demo MX charge",
	})
	if err != nil {
		t.Fatalf("CreateCharge failed: %v", err)
	}
	if !strings.HasPrefix(charge.ProviderTxID, "op_mx_") {
		t.Fatalf("expected op_mx_ prefix, got %q", charge.ProviderTxID)
	}
	if charge.Status != domain.PaymentStatusPending {
		t.Fatalf("expected PENDING status, got %s", charge.Status)
	}

	rawBody := []byte(`{"id":"evt_op_001","type":"charge.succeeded","transaction":{"id":"` + charge.ProviderTxID + `","status":"completed"}}`)
	headers := http.Header{}
	headers.Set(openpay.SignatureHeader, openpay.SignPayload(rawBody, secret))

	ev, err := client.VerifyAndParseWebhook(headers, rawBody)
	if err != nil {
		t.Fatalf("VerifyAndParseWebhook failed: %v", err)
	}
	if ev.Status != domain.PaymentStatusApproved {
		t.Fatalf("expected APPROVED status, got %s", ev.Status)
	}
	if ev.ProviderEventID != "evt_op_001" || ev.ProviderTxID != charge.ProviderTxID {
		t.Fatalf("unexpected parsed webhook event: %+v", ev)
	}

	// Reject tampered signature
	badHeaders := http.Header{}
	badHeaders.Set(openpay.SignatureHeader, "deadbeef")
	if _, err := client.VerifyAndParseWebhook(badHeaders, rawBody); !errors.Is(err, domain.ErrInvalidSignature) {
		t.Fatalf("expected ErrInvalidSignature, got %v", err)
	}

	// Reject missing signature
	if _, err := client.VerifyAndParseWebhook(http.Header{}, rawBody); !errors.Is(err, domain.ErrInvalidSignature) {
		t.Fatalf("expected ErrInvalidSignature on missing header, got %v", err)
	}
}
