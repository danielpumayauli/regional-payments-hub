export type Country = 'MX' | 'CO';
export type Currency = 'MXN' | 'COP';
export type Provider = 'openpay' | 'wompi';
export type PaymentStatus = 'PENDING' | 'APPROVED' | 'DECLINED' | 'ERROR';

export interface HealthResponse {
  status: string;
  service: string;
  environment: string;
  gateway_mode: string;
  database: string;
  timestamp: string;
}

export interface User {
  id: string;
  full_name: string;
  email: string;
  country: Country;
  created_at: string;
}

export interface ListUsersResponse {
  data: User[];
  total: number;
  limit: number;
  offset: number;
}

export interface CreatePaymentRequest {
  user_id: string;
  country: Country;
  currency: Currency;
  amount_cents: number;
  description: string;
}

export interface PaymentEvent {
  id: string;
  payment_id: string;
  provider: Provider;
  provider_event_id: string;
  event_type: string;
  payload: Record<string, unknown>;
  received_at: string;
}

export interface Payment {
  id: string;
  user_id: string;
  country: Country;
  currency: Currency;
  amount_cents: number;
  description: string;
  provider: Provider;
  provider_tx_id: string;
  status: PaymentStatus;
  checkout_url: string;
  created_at: string;
  updated_at: string;
  events?: PaymentEvent[];
}

export interface WebhookResult {
  payment_id: string;
  provider: Provider;
  event_type: string;
  status: PaymentStatus;
  duplicate: boolean;
}

export interface ApiErrorBody {
  error: string;
  message: string;
  request_id?: string;
}

export interface HttpTraceEntry {
  id: string;
  method: string;
  path: string;
  status: number;
  durationMs: number;
  requestId: string;
  idempotentReplay: boolean;
  timestamp: string;
  requestHeaders?: Record<string, string>;
  requestBody?: unknown;
  responseBody?: unknown;
}
