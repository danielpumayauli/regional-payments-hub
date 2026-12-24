import type { ApiErrorBody, HttpTraceEntry } from './types';

export type TraceListener = (entry: HttpTraceEntry) => void;

export class ApiError extends Error {
  readonly status: number;
  readonly code: string;
  readonly requestId: string;
  readonly body: unknown;

  constructor(status: number, code: string, message: string, requestId: string, body: unknown) {
    super(message);
    this.name = 'ApiError';
    this.status = status;
    this.code = code;
    this.requestId = requestId;
    this.body = body;
  }
}

export interface RequestResult<T> {
  data: T;
  status: number;
  headers: Headers;
}

export interface RequestOptions {
  method?: 'GET' | 'POST';
  headers?: Record<string, string>;
  rawBody?: string;
  body?: unknown;
  signal?: AbortSignal;
  onTrace?: TraceListener;
}

export async function apiRequest<T>(path: string, options: RequestOptions = {}): Promise<RequestResult<T>> {
  const method = options.method ?? 'GET';
  const startedAt = performance.now();

  const headers: Record<string, string> = {
    Accept: 'application/json',
    ...options.headers,
  };

  let bodyToSend: string | undefined;
  let traceReqBody: unknown;

  if (options.rawBody !== undefined) {
    bodyToSend = options.rawBody;
    headers['Content-Type'] = headers['Content-Type'] ?? 'application/json';
    try {
      traceReqBody = JSON.parse(options.rawBody);
    } catch {
      traceReqBody = options.rawBody;
    }
  } else if (options.body !== undefined) {
    bodyToSend = JSON.stringify(options.body);
    headers['Content-Type'] = 'application/json';
    traceReqBody = options.body;
  }

  const response = await fetch(path, {
    method,
    headers,
    body: bodyToSend,
    signal: options.signal,
  });

  const durationMs = Math.round(performance.now() - startedAt);
  const requestId = response.headers.get('X-Request-ID') ?? '';
  const idempotentReplay = response.headers.get('X-Idempotent-Replay') === 'true';

  const text = await response.text();
  let parsed: unknown = null;
  if (text) {
    try {
      parsed = JSON.parse(text);
    } catch {
      parsed = { raw: text };
    }
  }

  options.onTrace?.({
    id: `${Date.now()}-${Math.random().toString(16).slice(2, 8)}`,
    method,
    path,
    status: response.status,
    durationMs,
    requestId,
    idempotentReplay,
    timestamp: new Date().toISOString(),
    requestHeaders: Object.keys(headers).length > 0 ? headers : undefined,
    requestBody: traceReqBody,
    responseBody: parsed,
  });

  if (!response.ok) {
    const errBody = parsed as Partial<ApiErrorBody> | null;
    throw new ApiError(
      response.status,
      errBody?.error ?? 'request_failed',
      errBody?.message ?? `HTTP ${response.status} error`,
      errBody?.request_id ?? requestId,
      parsed,
    );
  }

  return {
    data: parsed as T,
    status: response.status,
    headers: response.headers,
  };
}
