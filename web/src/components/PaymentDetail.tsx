import { type FormEvent, useState } from 'react';
import type { Payment } from '../api/types';
import { formatAmount, formatTimestamp, providerLabel } from '../lib/format';

interface PaymentDetailProps {
  payment: Payment | null;
  loading: boolean;
  error: string | null;
  onRefresh: (paymentId: string) => void;
}

export function PaymentDetail({ payment, loading, error, onRefresh }: PaymentDetailProps) {
  const [lookupId, setLookupId] = useState('');

  const handleLookup = (e: FormEvent) => {
    e.preventDefault();
    const trimmed = lookupId.trim();
    if (trimmed) {
      onRefresh(trimmed);
    }
  };

  return (
    <section className="card" aria-labelledby="payment-detail-title">
      <div className="card-header">
        <div className="card-title-group">
          <span className="step-badge">03</span>
          <div>
            <h2 id="payment-detail-title" className="card-title">
              Inspector de pago
            </h2>
            <div className="card-endpoint">
              <span className="method-badge get">GET</span>
              <span>/api/v1/payments/{'{id}'}</span>
            </div>
          </div>
        </div>
        {payment && (
          <button
            type="button"
            className="btn btn-sm"
            onClick={() => onRefresh(payment.id)}
            disabled={loading}
          >
            {loading ? 'Actualizando...' : 'Actualizar'}
          </button>
        )}
      </div>

      <div className="card-body">
        <form className="input-inline" style={{ marginBottom: '0.9rem' }} onSubmit={handleLookup}>
          <input
            type="text"
            className="input mono"
            aria-label="Buscar pago por UUID"
            placeholder="Pega un UUID de pago para consultar..."
            value={lookupId}
            onChange={(e) => setLookupId(e.target.value)}
          />
          <button type="submit" className="btn btn-sm" disabled={loading || !lookupId.trim()}>
            Consultar
          </button>
        </form>

        {error && (
          <div className="callout err" role="alert" style={{ marginBottom: '0.85rem' }}>
            {error}
          </div>
        )}

        {!payment ? (
          <div className="empty-state">
            Crea un pago en el paso 02 (o pega un UUID existente) para ver su estado normalizado y el historial de webhooks.
          </div>
        ) : (
          <>
            <div className="kv-grid">
              <div className="kv-item">
                <div className="kv-key">Estado</div>
                <div className="kv-val">
                  <span className={`badge ${payment.status.toLowerCase()}`}>{payment.status}</span>
                </div>
              </div>
              <div className="kv-item">
                <div className="kv-key">Pasarela / País</div>
                <div className="kv-val">
                  {providerLabel(payment.provider)} · {payment.country}
                </div>
              </div>
              <div className="kv-item">
                <div className="kv-key">ID de pago</div>
                <div className="kv-val">{payment.id}</div>
              </div>
              <div className="kv-item">
                <div className="kv-key">ID transacción pasarela</div>
                <div className="kv-val">{payment.provider_tx_id}</div>
              </div>
              <div className="kv-item">
                <div className="kv-key">Monto</div>
                <div className="kv-val">
                  {formatAmount(payment.amount_cents, payment.currency)} ({payment.amount_cents} centavos)
                </div>
              </div>
              <div className="kv-item">
                <div className="kv-key">Actualizado</div>
                <div className="kv-val">{formatTimestamp(payment.updated_at)}</div>
              </div>
              <div className="kv-item" style={{ gridColumn: '1 / -1' }}>
                <div className="kv-key">URL de checkout (mock / sandbox)</div>
                <div className="kv-val">{payment.checkout_url || '—'}</div>
              </div>
            </div>

            <div className="kv-key">Historial de webhooks ({payment.events?.length ?? 0})</div>
            {!payment.events || payment.events.length === 0 ? (
              <div className="callout" style={{ marginTop: '0.45rem' }}>
                Aún no se recibieron webhooks. Usa el paso 04 para simular una notificación firmada.
              </div>
            ) : (
              <div className="event-list">
                {payment.events.map((ev) => (
                  <div key={ev.id} className="event-item">
                    <div className="event-top">
                      <strong>
                        {ev.provider} · {ev.event_type}
                      </strong>
                      <span className="card-endpoint">{formatTimestamp(ev.received_at)}</span>
                    </div>
                    <div className="user-meta">event_id: {ev.provider_event_id}</div>
                  </div>
                ))}
              </div>
            )}
          </>
        )}
      </div>
    </section>
  );
}
