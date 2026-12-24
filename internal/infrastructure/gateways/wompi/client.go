package wompi

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/dpumayauli/regional-payments-hub/internal/config"
	"github.com/dpumayauli/regional-payments-hub/internal/domain"
)

const ChecksumHeader = "X-Event-Checksum"

// Client implements domain.PaymentGateway for Wompi Colombia (CO / COP).
type Client struct {
	mode       config.GatewayMode
	cfg        config.WompiConfig
	httpClient *http.Client
}

// NewClient creates a Wompi CO adapter configured for mock or sandbox execution.
func NewClient(mode config.GatewayMode, cfg config.WompiConfig, httpClient *http.Client) *Client {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 10 * time.Second}
	}
	return &Client{
		mode:       mode,
		cfg:        cfg,
		httpClient: httpClient,
	}
}

func (c *Client) Provider() domain.Provider { return domain.ProviderWompi }
func (c *Client) Country() domain.Country   { return domain.CountryCO }

// CreateCharge initiates a Wompi CO checkout payment link in mock or sandbox mode.
func (c *Client) CreateCharge(ctx context.Context, req domain.ChargeRequest) (domain.ChargeResponse, error) {
	if c.mode == config.GatewayModeMock {
		txID := "wmp_co_" + randomHex(8)
		return domain.ChargeResponse{
			ProviderTxID: txID,
			CheckoutURL:  fmt.Sprintf("https://checkout.wompi.co/l/mock/%s", txID),
			Status:       domain.PaymentStatusPending,
		}, nil
	}

	return c.createSandboxPaymentLink(ctx, req)
}

type sandboxPaymentLinkPayload struct {
	Name            string `json:"name"`
	Description     string `json:"description"`
	SingleUse       bool   `json:"single_use"`
	CollectShipping bool   `json:"collect_shipping"`
	Currency        string `json:"currency"`
	AmountInCents   int64  `json:"amount_in_cents"`
	SKU             string `json:"sku"`
}

type sandboxPaymentLinkResponse struct {
	Data struct {
		ID string `json:"id"`
	} `json:"data"`
}

func (c *Client) createSandboxPaymentLink(ctx context.Context, req domain.ChargeRequest) (domain.ChargeResponse, error) {
	endpoint := fmt.Sprintf("%s/payment_links", strings.TrimRight(c.cfg.BaseURL, "/"))

	desc := req.Description
	if desc == "" {
		desc = "Regional Payments Hub Demo Payment"
	}

	payload := sandboxPaymentLinkPayload{
		Name:            "Order " + req.PaymentID[:8],
		Description:     desc,
		SingleUse:       true,
		CollectShipping: false,
		Currency:        string(req.Currency),
		AmountInCents:   req.AmountCents,
		SKU:             req.PaymentID,
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return domain.ChargeResponse{}, fmt.Errorf("%w: marshal wompi payload: %v", domain.ErrGatewayFailure, err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return domain.ChargeResponse{}, fmt.Errorf("%w: build wompi request: %v", domain.ErrGatewayFailure, err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+c.cfg.PrivateKey)

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return domain.ChargeResponse{}, fmt.Errorf("%w: wompi http call: %v", domain.ErrGatewayFailure, err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return domain.ChargeResponse{}, fmt.Errorf("%w: read wompi response: %v", domain.ErrGatewayFailure, err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return domain.ChargeResponse{}, fmt.Errorf("%w: wompi returned HTTP %d", domain.ErrGatewayFailure, resp.StatusCode)
	}

	var parsed sandboxPaymentLinkResponse
	if err := json.Unmarshal(respBody, &parsed); err != nil {
		return domain.ChargeResponse{}, fmt.Errorf("%w: decode wompi response: %v", domain.ErrGatewayFailure, err)
	}

	return domain.ChargeResponse{
		ProviderTxID: parsed.Data.ID,
		CheckoutURL:  fmt.Sprintf("https://checkout.wompi.co/l/%s", parsed.Data.ID),
		Status:       domain.PaymentStatusPending,
	}, nil
}

type webhookEnvelope struct {
	Event     string         `json:"event"`
	Timestamp int64          `json:"timestamp"`
	Data      map[string]any `json:"data"`
	Signature struct {
		Properties []string `json:"properties"`
		Checksum   string   `json:"checksum"`
	} `json:"signature"`
}

// VerifyAndParseWebhook validates Wompi's official SHA-256 event checksum
// (concatenating values of signature.properties + timestamp + events_secret)
// and normalizes the transaction update into a domain.WebhookEvent.
func (c *Client) VerifyAndParseWebhook(headers http.Header, rawBody []byte) (domain.WebhookEvent, error) {
	dec := json.NewDecoder(bytes.NewReader(rawBody))
	dec.UseNumber()

	var env webhookEnvelope
	if err := dec.Decode(&env); err != nil {
		return domain.WebhookEvent{}, fmt.Errorf("%w: malformed wompi webhook json", domain.ErrInvalidInput)
	}

	if env.Event == "" || env.Timestamp == 0 || len(env.Signature.Properties) == 0 {
		return domain.WebhookEvent{}, fmt.Errorf("%w: wompi webhook requires event, timestamp, and signature.properties", domain.ErrInvalidInput)
	}

	providedChecksum := strings.ToLower(strings.TrimSpace(env.Signature.Checksum))
	if hdr := strings.ToLower(strings.TrimSpace(headers.Get(ChecksumHeader))); hdr != "" {
		if providedChecksum != "" && providedChecksum != hdr {
			return domain.WebhookEvent{}, fmt.Errorf("%w: wompi header checksum does not match payload checksum", domain.ErrInvalidSignature)
		}
		providedChecksum = hdr
	}
	if providedChecksum == "" {
		return domain.WebhookEvent{}, fmt.Errorf("%w: missing wompi checksum", domain.ErrInvalidSignature)
	}

	expected, err := ComputeChecksum(env.Signature.Properties, env.Data, env.Timestamp, c.cfg.EventsSecret)
	if err != nil {
		return domain.WebhookEvent{}, fmt.Errorf("%w: %v", domain.ErrInvalidSignature, err)
	}

	if subtle.ConstantTimeCompare([]byte(providedChecksum), []byte(expected)) != 1 {
		return domain.WebhookEvent{}, fmt.Errorf("%w: wompi checksum mismatch", domain.ErrInvalidSignature)
	}

	txID, ok := extractStringPath(env.Data, "transaction.id")
	if !ok || txID == "" {
		return domain.WebhookEvent{}, fmt.Errorf("%w: missing data.transaction.id", domain.ErrInvalidInput)
	}
	txStatus, _ := extractStringPath(env.Data, "transaction.status")

	eventID := fmt.Sprintf("%s:%s:%d", env.Event, txID, env.Timestamp)

	return domain.WebhookEvent{
		Provider:        domain.ProviderWompi,
		ProviderEventID: eventID,
		ProviderTxID:    txID,
		EventType:       env.Event,
		Status:          mapStatus(txStatus),
		RawPayload:      json.RawMessage(rawBody),
	}, nil
}

// ComputeChecksum implements Wompi's SHA-256 event signature formula.
func ComputeChecksum(properties []string, data map[string]any, timestamp int64, eventsSecret string) (string, error) {
	var b strings.Builder
	for _, prop := range properties {
		val, ok := extractStringPath(data, prop)
		if !ok {
			return "", fmt.Errorf("signature property %q not found in data", prop)
		}
		b.WriteString(val)
	}
	b.WriteString(strconv.FormatInt(timestamp, 10))
	b.WriteString(eventsSecret)

	sum := sha256.Sum256([]byte(b.String()))
	return hex.EncodeToString(sum[:]), nil
}

func extractStringPath(root map[string]any, path string) (string, bool) {
	parts := strings.Split(path, ".")
	var current any = root
	for _, p := range parts {
		m, ok := current.(map[string]any)
		if !ok {
			return "", false
		}
		current, ok = m[p]
		if !ok {
			return "", false
		}
	}

	switch v := current.(type) {
	case string:
		return v, true
	case json.Number:
		return v.String(), true
	case float64:
		return strconv.FormatInt(int64(v), 10), true
	case int64:
		return strconv.FormatInt(v, 10), true
	case int:
		return strconv.Itoa(v), true
	case bool:
		return strconv.FormatBool(v), true
	default:
		return "", false
	}
}

func mapStatus(status string) domain.PaymentStatus {
	switch strings.ToUpper(strings.TrimSpace(status)) {
	case "APPROVED":
		return domain.PaymentStatusApproved
	case "DECLINED", "VOIDED":
		return domain.PaymentStatusDeclined
	case "ERROR":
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
