package domain

import "time"

// Country represents supported LATAM countries in the regional hub.
type Country string

const (
	CountryMX Country = "MX"
	CountryCO Country = "CO"
)

// IsValid reports whether the country code is supported.
func (c Country) IsValid() bool {
	return c == CountryMX || c == CountryCO
}

// ExpectedCurrency returns the canonical ISO-4217 currency for the country.
func (c Country) ExpectedCurrency() Currency {
	switch c {
	case CountryMX:
		return CurrencyMXN
	case CountryCO:
		return CurrencyCOP
	default:
		return ""
	}
}

// User represents an anonymized customer profile stored in PostgreSQL.
type User struct {
	ID        string    `json:"id"`
	FullName  string    `json:"full_name"`
	Email     string    `json:"email"`
	Country   Country   `json:"country"`
	CreatedAt time.Time `json:"created_at"`
}

// ListUsersFilter controls filtering and pagination for GET /api/v1/users.
type ListUsersFilter struct {
	Country Country
	Limit   int
	Offset  int
}
