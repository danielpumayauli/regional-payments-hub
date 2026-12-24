package gateways

import (
	"fmt"

	"github.com/dpumayauli/regional-payments-hub/internal/domain"
)

// Registry routes payment operations to the concrete gateway adapter by country or provider.
type Registry struct {
	byCountry  map[domain.Country]domain.PaymentGateway
	byProvider map[domain.Provider]domain.PaymentGateway
}

// NewRegistry registers one or more PaymentGateway adapters.
func NewRegistry(adapters ...domain.PaymentGateway) *Registry {
	reg := &Registry{
		byCountry:  make(map[domain.Country]domain.PaymentGateway, len(adapters)),
		byProvider: make(map[domain.Provider]domain.PaymentGateway, len(adapters)),
	}
	for _, gw := range adapters {
		reg.byCountry[gw.Country()] = gw
		reg.byProvider[gw.Provider()] = gw
	}
	return reg
}

// ForCountry resolves the active gateway adapter for a LATAM country (MX -> Openpay, CO -> Wompi).
func (r *Registry) ForCountry(country domain.Country) (domain.PaymentGateway, error) {
	gw, ok := r.byCountry[country]
	if !ok {
		return nil, fmt.Errorf("%w: %s", domain.ErrUnsupportedCountry, country)
	}
	return gw, nil
}

// ForProvider resolves the gateway adapter by provider identifier (openpay | wompi).
func (r *Registry) ForProvider(provider domain.Provider) (domain.PaymentGateway, error) {
	gw, ok := r.byProvider[provider]
	if !ok {
		return nil, fmt.Errorf("%w: %s", domain.ErrUnsupportedProvider, provider)
	}
	return gw, nil
}
