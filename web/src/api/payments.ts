import { apiRequest, type RequestResult, type TraceListener } from './client';
import type {
  Country,
  CreatePaymentRequest,
  HealthResponse,
  ListUsersResponse,
  Payment,
  Provider,
  WebhookResult,
} from './types';

export function getHealth(signal?: AbortSignal, onTrace?: TraceListener): Promise<RequestResult<HealthResponse>> {
  return apiRequest<HealthResponse>('/health', { signal, onTrace });
}

export function listUsers(
  country?: Country | 'ALL',
  signal?: AbortSignal,
  onTrace?: TraceListener,
): Promise<RequestResult<ListUsersResponse>> {
  const params = new URLSearchParams();
  if (country && country !== 'ALL') {
    params.set('country', country);
  }
  const qs = params.toString();
  return apiRequest<ListUsersResponse>(qs ? `/api/v1/users?${qs}` : '/api/v1/users', {
    signal,
    onTrace,
  });
}

export function createPayment(
  payload: CreatePaymentRequest,
  idempotencyKey: string,
  onTrace?: TraceListener,
): Promise<RequestResult<Payment>> {
  return apiRequest<Payment>('/api/v1/payments', {
    method: 'POST',
    headers: { 'Idempotency-Key': idempotencyKey },
    body: payload,
    onTrace,
  });
}

export function getPaymentById(
  id: string,
  signal?: AbortSignal,
  onTrace?: TraceListener,
): Promise<RequestResult<Payment>> {
  return apiRequest<Payment>(`/api/v1/payments/${encodeURIComponent(id)}`, {
    signal,
    onTrace,
  });
}

export function sendWebhook(
  provider: Provider,
  rawBody: string,
  extraHeaders: Record<string, string>,
  onTrace?: TraceListener,
): Promise<RequestResult<WebhookResult>> {
  return apiRequest<WebhookResult>(`/api/v1/webhooks/${provider}`, {
    method: 'POST',
    headers: {
      'Content-Type': 'application/json',
      ...extraHeaders,
    },
    rawBody,
    onTrace,
  });
}
