import { useState } from 'react';
import type { Payment, WebhookResult } from '../api/types';
import { computeWompiChecksum, signOpenpayPayload } from '../lib/crypto';
import { generateEventId, providerLabel } from '../lib/format';

export interface WebhookDispatch {
  provider: Payment['provider'];
  rawBody: string;
  headers: Record<string, string>;
  label: string;
}

interface WebhookSimulatorProps {
  payment: Payment | null;
  gatewayMode: string | null;
  sending: boolean;
  lastResult: WebhookResult | null;
  error: string | null;
  onSend: (dispatch: WebhookDispatch) => Promise<void>;
}

const DEFAULT_OPENPAY_SECRET =
  import.meta.env.VITE_MOCK_OPENPAY_WEBHOOK_SECRET ?? 'whsec_mock_openpay';
const DEFAULT_WOMPI_SECRET =
  import.meta.env.VITE_MOCK_WOMPI_EVENTS_SECRET ?? 'test_events_mock_wompi';

export function WebhookSimulator({
  payment,
  gatewayMode,
  sending,
  lastResult,
  error,
  onSend,
}: WebhookSimulatorProps) {
  const [openpaySecret, setOpenpaySecret] = useState(DEFAULT_OPENPAY_SECRET);
  const [wompiSecret, setWompiSecret] = useState(DEFAULT_WOMPI_SECRET);
  const [lastDispatch, setLastDispatch] = useState<WebhookDispatch | null>(null);
  const [localError, setLocalError] = useState<string | null>(null);

  const buildAndSend = async (outcome: 'APPROVED' | 'DECLINED', invalidSig = false) => {
    if (!payment) return;
    setLocalError(null);

    try {
      let dispatch: WebhookDispatch;

      if (payment.provider === 'openpay') {
        const bodyObj = {
          id: generateEventId('evt_op'),
          type: outcome === 'APPROVED' ? 'charge.succeeded' : 'charge.failed',
          transaction: {
            id: payment.provider_tx_id,
            status: outcome === 'APPROVED' ? 'completed' : 'failed',
          },
        };
        const rawBody = JSON.stringify(bodyObj);
        const signature = invalidSig
          ? '0000000000000000invalid_signature'
          : await signOpenpayPayload(rawBody, openpaySecret);

        dispatch = {
          provider: 'openpay',
          rawBody,
          headers: { 'X-Openpay-Signature': signature },
          label: invalidSig ? 'invalid signature' : outcome,
        };
      } else {
        const timestamp = Math.floor(Date.now() / 1000);
        const properties = ['transaction.id', 'transaction.status', 'transaction.amount_in_cents'];
        const checksum = invalidSig
          ? '0000000000000000000000000000000000000000000000000000000000000000'
          : await computeWompiChecksum(
              [payment.provider_tx_id, outcome, payment.amount_cents],
              timestamp,
              wompiSecret,
            );

        const bodyObj = {
          event: 'transaction.updated',
          timestamp,
          data: {
            transaction: {
              id: payment.provider_tx_id,
              status: outcome,
              amount_in_cents: payment.amount_cents,
            },
          },
          signature: {
            properties,
            checksum,
          },
        };

        dispatch = {
          provider: 'wompi',
          rawBody: JSON.stringify(bodyObj),
          headers: { 'X-Event-Checksum': checksum },
          label: invalidSig ? 'invalid checksum' : outcome,
        };
      }

      if (!invalidSig) {
        setLastDispatch(dispatch);
      }
      await onSend(dispatch);
    } catch (err) {
      setLocalError(err instanceof Error ? err.message : 'No se pudo firmar el payload del webhook.');
    }
  };

  const handleDuplicate = async () => {
    if (!lastDispatch) return;
    setLocalError(null);
    await onSend(lastDispatch);
  };

  const isSandbox = gatewayMode === 'sandbox';

  return (
    <section className="card" aria-labelledby="webhook-sim-title">
      <div className="card-header">
        <div className="card-title-group">
          <span className="step-badge">04</span>
          <div>
            <h2 id="webhook-sim-title" className="card-title">
              Simulador de webhooks firmados
            </h2>
            <div className="card-endpoint">
              <span className="method-badge post">POST</span>
              <span>/api/v1/webhooks/{payment?.provider ?? '{provider}'}</span>
            </div>
          </div>
        </div>
        {payment && (
          <span className={`badge ${payment.country === 'MX' ? 'mx' : 'co'}`}>
            {payment.provider === 'openpay' ? 'HMAC-SHA256' : 'SHA-256 Checksum'}
          </span>
        )}
      </div>

      <div className="card-body">
        <div className="callout warn" style={{ marginBottom: '0.85rem' }}>
          <strong>Solo para demo local:</strong> las firmas se calculan en el navegador con Web Crypto API
          para probar el backend en Go sin depender de callbacks externos. En producción, los secretos
          de webhook siempre deben mantenerse únicamente en el servidor.
        </div>

        {isSandbox && (
          <div className="callout" style={{ marginBottom: '0.85rem' }}>
            El backend está en <code>GATEWAY_MODE=sandbox</code>. Los webhooks reales llegan directamente desde{' '}
            {payment ? providerLabel(payment.provider) : 'la pasarela'}.
          </div>
        )}

        {!payment ? (
          <div className="empty-state">Selecciona o crea un pago primero para simular su webhook.</div>
        ) : (
          <>
            <div className="form-field" style={{ marginBottom: '0.85rem' }}>
              <label className="form-label" htmlFor="wh-secret">
                {payment.provider === 'openpay'
                  ? 'Secreto webhook mock de Openpay (OPENPAY_WEBHOOK_SECRET)'
                  : 'Secreto de eventos mock de Wompi (WOMPI_EVENTS_SECRET)'}
              </label>
              <input
                id="wh-secret"
                type="text"
                className="input mono"
                value={payment.provider === 'openpay' ? openpaySecret : wompiSecret}
                onChange={(e) => {
                  if (payment.provider === 'openpay') {
                    setOpenpaySecret(e.target.value);
                  } else {
                    setWompiSecret(e.target.value);
                  }
                }}
              />
            </div>

            <div className="btn-row" style={{ marginBottom: '0.85rem' }}>
              <button
                type="button"
                className="btn btn-success"
                disabled={sending}
                onClick={() => void buildAndSend('APPROVED')}
              >
                Simular APPROVED
              </button>
              <button
                type="button"
                className="btn btn-danger"
                disabled={sending}
                onClick={() => void buildAndSend('DECLINED')}
              >
                Simular DECLINED
              </button>
              <button
                type="button"
                className="btn"
                disabled={sending || !lastDispatch || lastDispatch.provider !== payment.provider}
                onClick={() => void handleDuplicate()}
              >
                Reenviar duplicado
              </button>
              <button
                type="button"
                className="btn"
                disabled={sending}
                onClick={() => void buildAndSend('APPROVED', true)}
              >
                Probar firma inválida (401)
              </button>
            </div>

            {(localError || error) && (
              <div className="callout err" role="alert">
                {localError ?? error}
              </div>
            )}

            {lastResult && !error && !localError && (
              <div className="callout ok" role="status">
                Webhook aceptado: <code>{lastResult.event_type}</code> → estado{' '}
                <strong>{lastResult.status}</strong> · duplicado:{' '}
                <strong>{String(lastResult.duplicate)}</strong>
              </div>
            )}
          </>
        )}
      </div>
    </section>
  );
}
