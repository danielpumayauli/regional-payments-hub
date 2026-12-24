package openpay

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/dpumayauli/regional-payments-hub/internal/config"
	"github.com/dpumayauli/regional-payments-hub/internal/domain"
)

const SignatureHeader = "X-Openpay-Signature"

// Client implements domain.PaymentGateway for Openpay Mexico (MX / MXN).
type Client struct {
	mode       config.GatewayMode
	cfg        config.OpenpayConfig
	httpClient *http.Client
}

// NewClient creates an Openpay MX adapter configured for mock or sandbox execution.
func NewClient(mode config.GatewayMode, cfg config.OpenpayConfig, httpClient *http.Client) *Client {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 10 * time.Second}
	}
	return &Client{
		mode:       mode,
		cfg:        cfg,
		httpClient: httpClient,
	}
}

func (c *Client) Provider() domain.Provider { return domain.ProviderOpenpay }
func (c *Client) Country() domain.Country   { return domain.CountryMX }

// CreateCharge initiates an Openpay MX charge in either mock or sandbox mode.
func (c *Client) CreateCharge(ctx context.Context, req domain.ChargeRequest) (domain.ChargeResponse, error) {
	if c.mode == config.GatewayModeMock {
		txID := "op_mx_" + randomHex(8)
		return domain.ChargeResponse{
			ProviderTxID: txID,
			CheckoutURL:  fmt.Sprintf("https://sandbox-dashboard.openpay.mx/paynet-pdf/mock/%s", txID),
			Status:       domain.PaymentStatusPending,
		}, nil
	}

	return c.createSandboxCharge(ctx, req)
}

type sandboxChargePayload struct {
	Method      string                 `json:"method"`
	Amount      float64                `json:"amount"`
	Currency    string                 `json:"currency"`
	Description string                 `json:"description"`
	OrderID     string                 `json:"order_id"`
	Customer    sandboxCustomerPayload `json:"customer"`
}

type sandboxCustomerPayload struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

type sandboxChargeResponse struct {
	ID            string `json:"id"`
	Status        string `json:"status"`
	PaymentMethod struct {
		URL string `json:"url"`
	} `json:"payment_method"`
}

func (c *Client) createSandboxCharge(ctx context.Context, req domain.ChargeRequest) (domain.ChargeResponse, error) {
	endpoint := fmt.Sprintf("%s/%s/charges", strings.TrimRight(c.cfg.BaseURL, "/"), c.cfg.MerchantID)

	payload := sandboxChargePayload{
		Method:      "store",
		Amount:      float64(req.AmountCents) / 100.0,
		Currency:    string(req.Currency),
		Description: req.Description,
		OrderID:     req.PaymentID,
		Customer: sandboxCustomerPayload{
			Name:  req.User.FullName,
			Email: req.User.Email,
		},
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return domain.ChargeResponse{}, fmt.Errorf("%w: marshal openpay payload: %v", domain.ErrGatewayFailure, err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return domain.ChargeResponse{}, fmt.Errorf("%w: build openpay request: %v", domain.ErrGatewayFailure, err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.SetBasicAuth(c.cfg.PrivateKey, "")

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return domain.ChargeResponse{}, fmt.Errorf("%w: openpay http call: %v", domain.ErrGatewayFailure, err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return domain.ChargeResponse{}, fmt.Errorf("%w: read openpay response: %v", domain.ErrGatewayFailure, err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return domain.ChargeResponse{}, fmt.Errorf("%w: openpay returned HTTP %d", domain.ErrGatewayFailure, resp.StatusCode)
	}

	var parsed sandboxChargeResponse
	if err := json.Unmarshal(respBody, &parsed); err != nil {
		return domain.ChargeResponse{}, fmt.Errorf("%w: decode openpay response: %v", domain.ErrGatewayFailure, err)
	}

	return domain.ChargeResponse{
		ProviderTxID: parsed.ID,
		CheckoutURL:  parsed.PaymentMethod.URL,
		Status:       mapStatus("", parsed.Status),
	}, nil
}

type webhookPayload struct {
	ID          string `json:"id"`
	Type        string `json:"type"`
	Transaction struct {
		ID     string `json:"id"`
		Status string `json:"status"`
	} `json:"transaction"`
}

// VerifyAndParseWebhook validates the HMAC-SHA256 X-Openpay-Signature header
// and normalizes the Openpay event into a domain.WebhookEvent.
func (c *Client) VerifyAndParseWebhook(headers http.Header, rawBody []byte) (domain.WebhookEvent, error) {
	sig := strings.TrimSpace(headers.Get(SignatureHeader))
	if sig == "" {
		return domain.WebhookEvent{}, fmt.Errorf("%w: missing %s header", domain.ErrInvalidSignature, SignatureHeader)
	}

	expected := SignPayload(rawBody, c.cfg.WebhookSecret)
	if !hmac.Equal([]byte(strings.ToLower(sig)), []byte(expected)) {
		return domain.WebhookEvent{}, fmt.Errorf("%w: openpay signature mismatch", domain.ErrInvalidSignature)
	}

	var payload webhookPayload
	if err := json.Unmarshal(rawBody, &payload); err != nil {
		return domain.WebhookEvent{}, fmt.Errorf("%w: malformed openpay webhook json", domain.ErrInvalidInput)
	}
	if payload.ID == "" || payload.Type == "" || payload.Transaction.ID == "" {
		return domain.WebhookEvent{}, fmt.Errorf("%w: openpay webhook requires id, type, and transaction.id", domain.ErrInvalidInput)
	}

	return domain.WebhookEvent{
		Provider:        domain.ProviderOpenpay,
		ProviderEventID: payload.ID,
		ProviderTxID:    payload.Transaction.ID,
		EventType:       payload.Type,
		Status:          mapStatus(payload.Type, payload.Transaction.Status),
		RawPayload:      json.RawMessage(rawBody),
	}, nil
}

// SignPayload calculates the lowercase hex HMAC-SHA256 signature for an Openpay webhook body.
func SignPayload(rawBody []byte, secret string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(rawBody)
	return hex.EncodeToString(mac.Sum(nil))
}

func mapStatus(eventType, txStatus string) domain.PaymentStatus {
	switch strings.ToLower(eventType) {
	case "charge.succeeded":
		return domain.PaymentStatusApproved
	case "charge.failed", "charge.cancelled", "charge.refunded":
		return domain.PaymentStatusDeclined
	}

	switch strings.ToLower(txStatus) {
	case "completed", "paid":
		return domain.PaymentStatusApproved
	case "failed", "cancelled", "expired":
		return domain.PaymentStatusDeclined
	case "error":
		return domain.PaymentStatusError
	default:
		return domain.PaymentStatusPending
	}
}

func randomHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}
