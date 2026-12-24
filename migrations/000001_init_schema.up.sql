-- Initial schema for regional-payments-hub (MX: Openpay, CO: Wompi)

CREATE TABLE IF NOT EXISTS users (
    id UUID PRIMARY KEY,
    full_name TEXT NOT NULL,
    email TEXT NOT NULL UNIQUE,
    country CHAR(2) NOT NULL CHECK (country IN ('MX', 'CO')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS payments (
    id UUID PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES users(id),
    country CHAR(2) NOT NULL CHECK (country IN ('MX', 'CO')),
    currency CHAR(3) NOT NULL CHECK (currency IN ('MXN', 'COP')),
    amount_cents BIGINT NOT NULL CHECK (amount_cents > 0),
    description TEXT NOT NULL DEFAULT '',
    provider TEXT NOT NULL CHECK (provider IN ('openpay', 'wompi')),
    provider_tx_id TEXT,
    status TEXT NOT NULL CHECK (status IN ('PENDING', 'APPROVED', 'DECLINED', 'ERROR')),
    checkout_url TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_payments_user_id ON payments(user_id);
CREATE INDEX IF NOT EXISTS idx_payments_provider_tx ON payments(provider, provider_tx_id);

CREATE TABLE IF NOT EXISTS payment_events (
    id UUID PRIMARY KEY,
    payment_id UUID NOT NULL REFERENCES payments(id) ON DELETE CASCADE,
    provider TEXT NOT NULL CHECK (provider IN ('openpay', 'wompi')),
    provider_event_id TEXT NOT NULL,
    event_type TEXT NOT NULL,
    payload JSONB NOT NULL,
    received_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_payment_events_provider_event UNIQUE (provider, provider_event_id)
);

CREATE INDEX IF NOT EXISTS idx_payment_events_payment_id ON payment_events(payment_id);

CREATE TABLE IF NOT EXISTS idempotency_keys (
    key TEXT PRIMARY KEY,
    payment_id UUID NOT NULL REFERENCES payments(id) ON DELETE CASCADE,
    request_hash TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Anonymized demo users for quick testing (GET /api/v1/users & POST /api/v1/payments)
INSERT INTO users (id, full_name, email, country) VALUES
    ('11111111-1111-4111-8111-111111111101', 'Ana Morales', 'ana.morales@example.mx', 'MX'),
    ('11111111-1111-4111-8111-111111111102', 'Carlos Mendoza', 'carlos.mendoza@example.mx', 'MX'),
    ('22222222-2222-4222-8222-222222222201', 'Laura Restrepo', 'laura.restrepo@example.co', 'CO'),
    ('22222222-2222-4222-8222-222222222202', 'Mateo Vargas', 'mateo.vargas@example.co', 'CO')
ON CONFLICT (id) DO NOTHING;
