import { type FormEvent } from 'react';
import type { Country, User } from '../api/types';
import {
  currencyForCountry,
  formatAmount,
  providerForCountry,
  providerLabel,
} from '../lib/format';

export interface PaymentFormState {
  userId: string;
  country: Country;
  amountCents: string;
  description: string;
  idempotencyKey: string;
}

interface PaymentFormProps {
  form: PaymentFormState;
  users: User[];
  submitting: boolean;
  hasLastSubmission: boolean;
  error: string | null;
  statusNote: string | null;
  onChange: (patch: Partial<PaymentFormState>) => void;
  onRegenerateKey: () => void;
  onSubmit: (e: FormEvent) => void;
  onReplaySame: () => void;
  onTriggerConflict: () => void;
}

export function PaymentForm({
  form,
  users,
  submitting,
  hasLastSubmission,
  error,
  statusNote,
  onChange,
  onRegenerateKey,
  onSubmit,
  onReplaySame,
  onTriggerConflict,
}: PaymentFormProps) {
  const currency = currencyForCountry(form.country);
  const provider = providerForCountry(form.country);
  const numericAmount = Number.parseInt(form.amountCents, 10);
  const amountPreview =
    Number.isFinite(numericAmount) && numericAmount > 0
      ? formatAmount(numericAmount, currency)
      : '—';

  return (
    <section className="card" aria-labelledby="payment-form-title">
      <div className="card-header">
        <div className="card-title-group">
          <span className="step-badge">02</span>
          <div>
            <h2 id="payment-form-title" className="card-title">
              Crear pago
            </h2>
            <div className="card-endpoint">
              <span className="method-badge post">POST</span>
              <span>/api/v1/payments</span>
            </div>
          </div>
        </div>
        <span className={`badge ${form.country === 'MX' ? 'mx' : 'co'}`}>
          Enrutado a {providerLabel(provider)} ({currency})
        </span>
      </div>

      <div className="card-body">
        <form className="form-grid" onSubmit={onSubmit}>
          <div className="form-field full">
            <label className="form-label" htmlFor="pay-user">
              <span>
                Usuario demo (<code>user_id</code>)
              </span>
            </label>
            <select
              id="pay-user"
              className="select mono"
              value={form.userId}
              onChange={(e) => {
                const chosen = users.find((u) => u.id === e.target.value);
                if (chosen) {
                  onChange({
                    userId: chosen.id,
                    country: chosen.country,
                    amountCents: chosen.country === 'MX' ? '49900' : '12000000',
                    description:
                      chosen.country === 'MX'
                        ? 'Orden demo MX — Openpay'
                        : 'Orden demo CO — Wompi',
                  });
                } else {
                  onChange({ userId: e.target.value });
                }
              }}
              required
            >
              <option value="" disabled>
                Selecciona un usuario...
              </option>
              {users.map((u) => (
                <option key={u.id} value={u.id}>
                  {u.full_name} ({u.country}) — {u.id.slice(0, 8)}...
                </option>
              ))}
            </select>
          </div>

          <div className="form-field">
            <label className="form-label" htmlFor="pay-country">
              País / Moneda
            </label>
            <select
              id="pay-country"
              className="select mono"
              value={form.country}
              onChange={(e) => {
                const next = e.target.value as Country;
                onChange({ country: next });
              }}
            >
              <option value="MX">MX — MXN (Openpay)</option>
              <option value="CO">CO — COP (Wompi)</option>
            </select>
          </div>

          <div className="form-field">
            <label className="form-label" htmlFor="pay-amount">
              <span>Monto (centavos)</span>
              <span className="form-hint">{amountPreview}</span>
            </label>
            <input
              id="pay-amount"
              className="input mono"
              type="number"
              min={1}
              step={1}
              value={form.amountCents}
              onChange={(e) => onChange({ amountCents: e.target.value })}
              required
            />
          </div>

          <div className="form-field full">
            <label className="form-label" htmlFor="pay-desc">
              Descripción
            </label>
            <input
              id="pay-desc"
              className="input"
              type="text"
              maxLength={255}
              value={form.description}
              onChange={(e) => onChange({ description: e.target.value })}
              placeholder="Pago regional de prueba"
            />
          </div>

          <div className="form-field full">
            <label className="form-label" htmlFor="pay-idem">
              Header Idempotency-Key
            </label>
            <div className="input-inline">
              <input
                id="pay-idem"
                className="input mono"
                type="text"
                value={form.idempotencyKey}
                onChange={(e) => onChange({ idempotencyKey: e.target.value })}
                required
              />
              <button type="button" className="btn btn-sm" onClick={onRegenerateKey}>
                Nueva llave
              </button>
            </div>
          </div>

          {error && (
            <div className="form-field full">
              <div className="callout err" role="alert">
                {error}
              </div>
            </div>
          )}

          {statusNote && (
            <div className="form-field full">
              <div className="callout ok" role="status">
                {statusNote}
              </div>
            </div>
          )}

          <div className="form-field full">
            <div className="btn-row">
              <button type="submit" className="btn btn-primary" disabled={submitting || !form.userId}>
                {submitting ? 'Enviando...' : 'Crear pago (201)'}
              </button>
              <button
                type="button"
                className="btn"
                onClick={onReplaySame}
                disabled={submitting || !hasLastSubmission}
              >
                Reenviar misma llave (200)
              </button>
              <button
                type="button"
                className="btn btn-danger"
                onClick={onTriggerConflict}
                disabled={submitting || !hasLastSubmission}
              >
                Probar conflicto (409)
              </button>
            </div>
          </div>
        </form>
      </div>
    </section>
  );
}
