package gateways_test

import (
	"errors"
	"testing"

	"github.com/dpumayauli/regional-payments-hub/internal/config"
	"github.com/dpumayauli/regional-payments-hub/internal/domain"
	"github.com/dpumayauli/regional-payments-hub/internal/infrastructure/gateways"
	"github.com/dpumayauli/regional-payments-hub/internal/infrastructure/gateways/openpay"
	"github.com/dpumayauli/regional-payments-hub/internal/infrastructure/gateways/wompi"
)

func TestRegistryRouting(t *testing.T) {
	reg := gateways.NewRegistry(
		openpay.NewClient(config.GatewayModeMock, config.OpenpayConfig{}, nil),
		wompi.NewClient(config.GatewayModeMock, config.WompiConfig{}, nil),
	)

	mxGW, err := reg.ForCountry(domain.CountryMX)
	if err != nil {
		t.Fatalf("expected MX gateway, got error: %v", err)
	}
	if mxGW.Provider() != domain.ProviderOpenpay {
		t.Fatalf("expected openpay for MX, got %s", mxGW.Provider())
	}

	coGW, err := reg.ForCountry(domain.CountryCO)
	if err != nil {
		t.Fatalf("expected CO gateway, got error: %v", err)
	}
	if coGW.Provider() != domain.ProviderWompi {
		t.Fatalf("expected wompi for CO, got %s", coGW.Provider())
	}

	if _, err := reg.ForCountry(domain.Country("PE")); !errors.Is(err, domain.ErrUnsupportedCountry) {
		t.Fatalf("expected ErrUnsupportedCountry, got %v", err)
	}

	if _, err := reg.ForProvider(domain.Provider("stripe")); !errors.Is(err, domain.ErrUnsupportedProvider) {
		t.Fatalf("expected ErrUnsupportedProvider, got %v", err)
	}
}
