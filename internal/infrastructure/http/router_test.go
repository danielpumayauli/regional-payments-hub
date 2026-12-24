package http_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/dpumayauli/regional-payments-hub/internal/application"
	"github.com/dpumayauli/regional-payments-hub/internal/config"
	"github.com/dpumayauli/regional-payments-hub/internal/domain"
	"github.com/dpumayauli/regional-payments-hub/internal/infrastructure/gateways"
	"github.com/dpumayauli/regional-payments-hub/internal/infrastructure/gateways/openpay"
	"github.com/dpumayauli/regional-payments-hub/internal/infrastructure/gateways/wompi"
	apphttp "github.com/dpumayauli/regional-payments-hub/internal/infrastructure/http"
)

type stubHealthChecker struct{ err error }

func (s stubHealthChecker) Health(context.Context) error { return s.err }

type stubUserRepo struct{ users []domain.User }

func (s *stubUserRepo) List(_ context.Context, f domain.ListUsersFilter) ([]domain.User, int, error) {
	var out []domain.User
	for _, u := range s.users {
		if f.Country == "" || u.Country == f.Country {
			out = append(out, u)
		}
	}
	return out, len(out), nil
}

func (s *stubUserRepo) GetByID(_ context.Context, id string) (domain.User, error) {
	for _, u := range s.users {
		if u.ID == id {
			return u, nil
		}
	}
	return domain.User{}, domain.ErrNotFound
}

type stubPaymentRepo struct {
	payments map[string]domain.Payment
	idem     map[string]struct{ id, hash string }
	events   map[string]bool
}

func newStubPaymentRepo() *stubPaymentRepo {
	return &stubPaymentRepo{
		payments: map[string]domain.Payment{},
		idem:     map[string]struct{ id, hash string }{},
		events:   map[string]bool{},
	}
}

func (r *stubPaymentRepo) FindByIdempotencyKey(_ context.Context, key string) (domain.Payment, string, bool, error) {
	rec, ok := r.idem[key]
	if !ok {
		return domain.Payment{}, "", false, nil
	}
	return r.payments[rec.id], rec.hash, true, nil
}

func (r *stubPaymentRepo) CreateWithIdempotency(_ context.Context, p domain.Payment, key, hash string) (domain.Payment, error) {
	now := time.Now().UTC()
	p.CreatedAt = now
	p.UpdatedAt = now
	r.payments[p.ID] = p
	r.idem[key] = struct{ id, hash string }{id: p.ID, hash: hash}
	return p, nil
}

func (r *stubPaymentRepo) GetByID(_ context.Context, id string) (domain.Payment, error) {
	p, ok := r.payments[id]
	if !ok {
		return domain.Payment{}, domain.ErrNotFound
	}
	return p, nil
}

func (r *stubPaymentRepo) FindByProviderTxID(_ context.Context, prov domain.Provider, txID string) (domain.Payment, error) {
	for _, p := range r.payments {
		if p.Provider == prov && p.ProviderTxID == txID {
			return p, nil
		}
	}
	return domain.Payment{}, domain.ErrNotFound
}

func (r *stubPaymentRepo) RecordWebhookEventAndUpdateStatus(_ context.Context, paymentID string, ev domain.PaymentEvent, st domain.PaymentStatus) (bool, error) {
	k := string(ev.Provider) + ":" + ev.ProviderEventID
	if r.events[k] {
		return true, nil
	}
	r.events[k] = true
	p := r.payments[paymentID]
	p.Status = st
	p.Events = append(p.Events, ev)
	r.payments[paymentID] = p
	return false, nil
}

func TestRouterEndpointsAndSwagger(t *testing.T) {
	const (
		mxUserID      = "11111111-1111-4111-8111-111111111101"
		openpaySecret = "whsec_mock_openpay"
	)

	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	userRepo := &stubUserRepo{users: []domain.User{
		{ID: mxUserID, FullName: "Ana Morales", Email: "ana@example.mx", Country: domain.CountryMX},
		{ID: "22222222-2222-4222-8222-222222222201", FullName: "Laura Restrepo", Email: "laura@example.co", Country: domain.CountryCO},
	}}
	paymentRepo := newStubPaymentRepo()
	reg := gateways.NewRegistry(
		openpay.NewClient(config.GatewayModeMock, config.OpenpayConfig{WebhookSecret: openpaySecret}, nil),
		wompi.NewClient(config.GatewayModeMock, config.WompiConfig{EventsSecret: "wompi_secret"}, nil),
	)

	userSvc := application.NewUserService(userRepo)
	paymentSvc := application.NewPaymentService(paymentRepo, userRepo, reg)

	router := apphttp.NewRouter(apphttp.RouterDeps{
		Logger:         logger,
		HealthHandler:  apphttp.NewHealthHandler(stubHealthChecker{}, "test", "mock"),
		UserHandler:    apphttp.NewUserHandler(userSvc, logger),
		PaymentHandler: apphttp.NewPaymentHandler(paymentSvc, logger),
		WebhookHandler: apphttp.NewWebhookHandler(paymentSvc, logger),
		SwaggerHandler: apphttp.NewSwaggerHandler(),
	})

	// 1. GET /health
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /health status = %d, want 200", rec.Code)
	}

	// 2. GET /api/v1/users?country=MX
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/users?country=MX", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/v1/users status = %d, want 200", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "Ana Morales") || strings.Contains(rec.Body.String(), "Laura Restrepo") {
		t.Fatalf("unexpected filtered users body: %s", rec.Body.String())
	}

	// 3. POST /api/v1/payments (MX -> Openpay)
	createBody := `{"user_id":"` + mxUserID + `","country":"MX","currency":"MXN","amount_cents":49900,"description":"Test MX"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/payments", bytes.NewBufferString(createBody))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "http-idem-1")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /api/v1/payments status = %d, body = %s", rec.Code, rec.Body.String())
	}

	var created domain.Payment
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("unmarshal payment: %v", err)
	}

	// Replay returns 200 + X-Idempotent-Replay: true
	reqReplay := httptest.NewRequest(http.MethodPost, "/api/v1/payments", bytes.NewBufferString(createBody))
	reqReplay.Header.Set("Content-Type", "application/json")
	reqReplay.Header.Set("Idempotency-Key", "http-idem-1")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, reqReplay)
	if rec.Code != http.StatusOK || rec.Header().Get("X-Idempotent-Replay") != "true" {
		t.Fatalf("expected 200 idempotent replay, got %d header=%q", rec.Code, rec.Header().Get("X-Idempotent-Replay"))
	}

	// 4. POST /api/v1/webhooks/openpay (bad sig -> 401, valid sig -> 200)
	whBody := []byte(`{"id":"evt_http_1","type":"charge.succeeded","transaction":{"id":"` + created.ProviderTxID + `","status":"completed"}}`)
	badWhReq := httptest.NewRequest(http.MethodPost, "/api/v1/webhooks/openpay", bytes.NewReader(whBody))
	badWhReq.Header.Set(openpay.SignatureHeader, "invalid")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, badWhReq)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for bad signature, got %d", rec.Code)
	}

	goodWhReq := httptest.NewRequest(http.MethodPost, "/api/v1/webhooks/openpay", bytes.NewReader(whBody))
	goodWhReq.Header.Set(openpay.SignatureHeader, openpay.SignPayload(whBody, openpaySecret))
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, goodWhReq)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for valid openpay webhook, got %d body=%s", rec.Code, rec.Body.String())
	}

	// 5. GET /api/v1/payments/{id} reflects APPROVED status
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/payments/"+created.ID, nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"APPROVED"`) {
		t.Fatalf("GET /api/v1/payments/{id} unexpected response: %d %s", rec.Code, rec.Body.String())
	}

	// 6. Swagger UI & OpenAPI YAML
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/swagger/", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "SwaggerUIBundle") {
		t.Fatalf("GET /swagger/ failed: %d", rec.Code)
	}

	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/swagger/openapi.yaml", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Regional Payments Hub API") {
		t.Fatalf("GET /swagger/openapi.yaml failed: %d", rec.Code)
	}
}
