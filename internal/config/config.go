package config

import (
	"fmt"
	"log/slog"
	"os"
	"strings"
)

// GatewayMode controls whether payment adapters run locally mocked or hit external sandboxes.
type GatewayMode string

const (
	GatewayModeMock    GatewayMode = "mock"
	GatewayModeSandbox GatewayMode = "sandbox"
)

// Config holds all 12-Factor runtime settings loaded from environment variables.
// In local runs these come from `.env`; in AWS ECS Fargate they are injected
// from ECS environment definitions and AWS Secrets Manager.
type Config struct {
	AppEnv      string
	AppPort     string
	LogLevel    slog.Level
	DatabaseURL string
	GatewayMode GatewayMode

	Openpay OpenpayConfig
	Wompi   WompiConfig
}

// OpenpayConfig holds Openpay (Mexico) integration parameters.
type OpenpayConfig struct {
	MerchantID    string
	PrivateKey    string
	WebhookSecret string
	BaseURL       string
}

// WompiConfig holds Wompi (Colombia) integration parameters.
type WompiConfig struct {
	PublicKey    string
	PrivateKey   string
	EventsSecret string
	BaseURL      string
}

// Load reads and validates environment variables into a Config struct.
func Load() (Config, error) {
	mode := GatewayMode(strings.ToLower(getEnv("GATEWAY_MODE", string(GatewayModeMock))))
	if mode != GatewayModeMock && mode != GatewayModeSandbox {
		return Config{}, fmt.Errorf("invalid GATEWAY_MODE %q: must be %q or %q", mode, GatewayModeMock, GatewayModeSandbox)
	}

	cfg := Config{
		AppEnv:      getEnv("APP_ENV", "local"),
		AppPort:     getEnv("APP_PORT", "8080"),
		LogLevel:    parseLogLevel(getEnv("LOG_LEVEL", "info")),
		DatabaseURL: strings.TrimSpace(os.Getenv("DATABASE_URL")),
		GatewayMode: mode,
		Openpay: OpenpayConfig{
			MerchantID:    getEnv("OPENPAY_MERCHANT_ID", "mock_merchant_mx"),
			PrivateKey:    getEnv("OPENPAY_PRIVATE_KEY", "sk_mock_openpay_private_key"),
			WebhookSecret: getEnv("OPENPAY_WEBHOOK_SECRET", "whsec_mock_openpay"),
			BaseURL:       getEnv("OPENPAY_BASE_URL", "https://sandbox-api.openpay.mx/v1"),
		},
		Wompi: WompiConfig{
			PublicKey:    getEnv("WOMPI_PUBLIC_KEY", "pub_test_mock_wompi"),
			PrivateKey:   getEnv("WOMPI_PRIVATE_KEY", "prv_test_mock_wompi"),
			EventsSecret: getEnv("WOMPI_EVENTS_SECRET", "test_events_mock_wompi"),
			BaseURL:      getEnv("WOMPI_BASE_URL", "https://sandbox.wompi.co/v1"),
		},
	}

	if cfg.DatabaseURL == "" {
		return Config{}, fmt.Errorf("DATABASE_URL is required")
	}

	if cfg.GatewayMode == GatewayModeSandbox {
		if err := validateSandboxConfig(cfg); err != nil {
			return Config{}, err
		}
	}

	return cfg, nil
}

func validateSandboxConfig(cfg Config) error {
	required := map[string]string{
		"OPENPAY_MERCHANT_ID":    cfg.Openpay.MerchantID,
		"OPENPAY_PRIVATE_KEY":    cfg.Openpay.PrivateKey,
		"OPENPAY_WEBHOOK_SECRET": cfg.Openpay.WebhookSecret,
		"WOMPI_PUBLIC_KEY":       cfg.Wompi.PublicKey,
		"WOMPI_PRIVATE_KEY":      cfg.Wompi.PrivateKey,
		"WOMPI_EVENTS_SECRET":    cfg.Wompi.EventsSecret,
	}

	for key, val := range required {
		if strings.TrimSpace(val) == "" || strings.Contains(val, "mock") {
			return fmt.Errorf("%s must be configured with a non-mock value when GATEWAY_MODE=sandbox", key)
		}
	}
	return nil
}

func getEnv(key, fallback string) string {
	if val, ok := os.LookupEnv(key); ok && strings.TrimSpace(val) != "" {
		return strings.TrimSpace(val)
	}
	return fallback
}

func parseLogLevel(raw string) slog.Level {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}
