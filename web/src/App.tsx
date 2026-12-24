import { type FormEvent, useCallback, useEffect, useState } from 'react';
import { ApiError } from './api/client';
import {
  createPayment,
  getHealth,
  getPaymentById,
  listUsers,
  sendWebhook,
} from './api/payments';
import type {
  Country,
  CreatePaymentRequest,
  HealthResponse,
  Payment,
  User,
  WebhookResult,
} from './api/types';
import { Header } from './components/Header';
import { PaymentDetail } from './components/PaymentDetail';
import { PaymentForm, type PaymentFormState } from './components/PaymentForm';
import { TracePanel } from './components/TracePanel';
import { UsersPanel } from './components/UsersPanel';
import { WebhookSimulator, type WebhookDispatch } from './components/WebhookSimulator';
import { useRequestTrace } from './hooks/useRequestTrace';
import { currencyForCountry, generateIdempotencyKey } from './lib/format';

interface LastSubmission {
  payload: CreatePaymentRequest;
  idempotencyKey: string;
}

export function App() {
  const { entries, pushTrace, clearTrace } = useRequestTrace();

  const [health, setHealth] = useState<HealthResponse | null>(null);
  const [healthError, setHealthError] = useState<string | null>(null);
  const [checkingHealth, setCheckingHealth] = useState(false);

  const [userFilter, setUserFilter] = useState<Country | 'ALL'>('ALL');
  const [users, setUsers] = useState<User[]>([]);
  const [usersLoading, setUsersLoading] = useState(false);
  const [usersError, setUsersError] = useState<string | null>(null);

  const [form, setForm] = useState<PaymentFormState>({
    userId: '',
    country: 'MX',
    amountCents: '49900',
    description: 'Orden demo MX — Openpay',
    idempotencyKey: generateIdempotencyKey('MX'),
  });
  const [creating, setCreating] = useState(false);
  const [createError, setCreateError] = useState<string | null>(null);
  const [createNote, setCreateNote] = useState<string | null>(null);
  const [lastSubmission, setLastSubmission] = useState<LastSubmission | null>(null);

  const [activePayment, setActivePayment] = useState<Payment | null>(null);
  const [paymentLoading, setPaymentLoading] = useState(false);
  const [paymentError, setPaymentError] = useState<string | null>(null);

  const [webhookSending, setWebhookSending] = useState(false);
  const [webhookResult, setWebhookResult] = useState<WebhookResult | null>(null);
  const [webhookError, setWebhookError] = useState<string | null>(null);

  const checkHealth = useCallback(
    async (signal?: AbortSignal) => {
      setCheckingHealth(true);
      setHealthError(null);
      try {
        const res = await getHealth(signal, pushTrace);
        setHealth(res.data);
      } catch (err) {
        if (err instanceof DOMException && err.name === 'AbortError') return;
        setHealth(null);
        setHealthError(err instanceof Error ? err.message : 'No se pudo consultar /health');
      } finally {
        setCheckingHealth(false);
      }
    },
    [pushTrace],
  );

  const fetchUsers = useCallback(
    async (country: Country | 'ALL', signal?: AbortSignal) => {
      setUsersLoading(true);
      setUsersError(null);
      try {
        const res = await listUsers(country, signal, pushTrace);
        setUsers(res.data.data);
        setForm((prev) => {
          if (prev.userId || res.data.data.length === 0) return prev;
          const first = res.data.data[0];
          if (!first) return prev;
          return {
            ...prev,
            userId: first.id,
            country: first.country,
            amountCents: first.country === 'MX' ? '49900' : '12000000',
            description:
              first.country === 'MX' ? 'Orden demo MX — Openpay' : 'Orden demo CO — Wompi',
            idempotencyKey: generateIdempotencyKey(first.country),
          };
        });
      } catch (err) {
        if (err instanceof DOMException && err.name === 'AbortError') return;
        setUsersError(err instanceof Error ? err.message : 'No se pudieron cargar los usuarios demo');
      } finally {
        setUsersLoading(false);
      }
    },
    [pushTrace],
  );

  const refreshPayment = useCallback(
    async (id: string) => {
      setPaymentLoading(true);
      setPaymentError(null);
      try {
        const res = await getPaymentById(id, undefined, pushTrace);
        setActivePayment(res.data);
      } catch (err) {
        setPaymentError(err instanceof Error ? err.message : 'No se pudo consultar el pago');
      } finally {
        setPaymentLoading(false);
      }
    },
    [pushTrace],
  );

  useEffect(() => {
    const controller = new AbortController();
    void checkHealth(controller.signal);
    return () => controller.abort();
  }, [checkHealth]);

  useEffect(() => {
    const controller = new AbortController();
    void fetchUsers(userFilter, controller.signal);
    return () => controller.abort();
  }, [fetchUsers, userFilter]);

  const handleSelectUser = (user: User) => {
    setForm({
      userId: user.id,
      country: user.country,
      amountCents: user.country === 'MX' ? '49900' : '12000000',
      description:
        user.country === 'MX' ? 'Orden demo MX — Openpay' : 'Orden demo CO — Wompi',
      idempotencyKey: generateIdempotencyKey(user.country),
    });
    setCreateError(null);
    setCreateNote(null);
  };

  const executeCreatePayment = async (payload: CreatePaymentRequest, idempotencyKey: string) => {
    setCreating(true);
    setCreateError(null);
    setCreateNote(null);
    setWebhookResult(null);
    setWebhookError(null);

    try {
      const res = await createPayment(payload, idempotencyKey, pushTrace);
      const isReplay = res.headers.get('X-Idempotent-Replay') === 'true';
      setActivePayment(res.data);
      setLastSubmission({ payload, idempotencyKey });
      setCreateNote(
        isReplay
          ? `Replay idempotente (HTTP ${res.status}): se devolvió el pago existente ${res.data.id}.`
          : `Pago creado ${res.data.id} (HTTP ${res.status}) enrutado a ${res.data.provider}.`,
      );
      await refreshPayment(res.data.id);
    } catch (err) {
      if (err instanceof ApiError) {
        setCreateError(`HTTP ${err.status} (${err.code}): ${err.message}`);
      } else {
        setCreateError(err instanceof Error ? err.message : 'No se pudo crear el pago');
      }
    } finally {
      setCreating(false);
    }
  };

  const handleCreateSubmit = (e: FormEvent) => {
    e.preventDefault();
    const amountCents = Number.parseInt(form.amountCents, 10);
    if (!Number.isFinite(amountCents) || amountCents <= 0) {
      setCreateError('El monto debe ser un entero positivo en centavos.');
      return;
    }

    const payload: CreatePaymentRequest = {
      user_id: form.userId,
      country: form.country,
      currency: currencyForCountry(form.country),
      amount_cents: amountCents,
      description: form.description.trim(),
    };
    void executeCreatePayment(payload, form.idempotencyKey.trim());
  };

  const handleReplaySame = () => {
    if (!lastSubmission) return;
    void executeCreatePayment(lastSubmission.payload, lastSubmission.idempotencyKey);
  };

  const handleTriggerConflict = () => {
    if (!lastSubmission) return;
    void executeCreatePayment(
      {
        ...lastSubmission.payload,
        amount_cents: lastSubmission.payload.amount_cents + 100,
      },
      lastSubmission.idempotencyKey,
    );
  };

  const handleSendWebhook = async (dispatch: WebhookDispatch) => {
    setWebhookSending(true);
    setWebhookError(null);
    try {
      const res = await sendWebhook(dispatch.provider, dispatch.rawBody, dispatch.headers, pushTrace);
      setWebhookResult(res.data);
      if (activePayment) {
        await refreshPayment(activePayment.id);
      }
    } catch (err) {
      setWebhookResult(null);
      if (err instanceof ApiError) {
        setWebhookError(`HTTP ${err.status} (${err.code}): ${err.message}`);
      } else {
        setWebhookError(err instanceof Error ? err.message : 'Falló el envío del webhook');
      }
    } finally {
      setWebhookSending(false);
    }
  };

  return (
    <>
      <Header
        health={health}
        healthError={healthError}
        checkingHealth={checkingHealth}
        onRefreshHealth={() => void checkHealth()}
      />

      <main className="page-container">
        <div className="hero-strip">
          <div>
            <div className="section-kicker">Flujo interactivo mock</div>
            <h1>Sandbox de pagos multipasarela</h1>
            <p>
              Prueba los 5 endpoints del API en Go de principio a fin: elige un usuario anonimizado,
              crea un pago idempotente enrutado a <strong>Openpay MX</strong> o <strong>Wompi CO</strong>,
              simula webhooks firmados e inspecciona cada payload HTTP.
            </p>
          </div>
          <span className="callout warn">{health?.gateway_mode === 'sandbox' ? 'MODO SANDBOX' : 'MODO MOCK'}</span>
        </div>

        <div className="workspace-grid">
          <div className="col-5 stack-col">
            <UsersPanel
              users={users}
              filter={userFilter}
              selectedUserId={form.userId}
              loading={usersLoading}
              error={usersError}
              onFilterChange={setUserFilter}
              onSelectUser={handleSelectUser}
              onReload={() => void fetchUsers(userFilter)}
            />

            <PaymentForm
              form={form}
              users={users}
              submitting={creating}
              hasLastSubmission={lastSubmission !== null}
              error={createError}
              statusNote={createNote}
              onChange={(patch) => setForm((prev) => ({ ...prev, ...patch }))}
              onRegenerateKey={() =>
                setForm((prev) => ({
                  ...prev,
                  idempotencyKey: generateIdempotencyKey(prev.country),
                }))
              }
              onSubmit={handleCreateSubmit}
              onReplaySame={handleReplaySame}
              onTriggerConflict={handleTriggerConflict}
            />
          </div>

          <div className="col-7 stack-col">
            <PaymentDetail
              payment={activePayment}
              loading={paymentLoading}
              error={paymentError}
              onRefresh={(id) => void refreshPayment(id)}
            />

            <WebhookSimulator
              payment={activePayment}
              gatewayMode={health?.gateway_mode ?? null}
              sending={webhookSending}
              lastResult={webhookResult}
              error={webhookError}
              onSend={handleSendWebhook}
            />
          </div>

          <div className="col-12">
            <TracePanel entries={entries} onClear={clearTrace} />
          </div>
        </div>
      </main>
    </>
  );
}
