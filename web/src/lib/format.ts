import type { Country, Currency, Provider } from '../api/types';

export function currencyForCountry(country: Country): Currency {
  return country === 'MX' ? 'MXN' : 'COP';
}

export function providerForCountry(country: Country): Provider {
  return country === 'MX' ? 'openpay' : 'wompi';
}

export function providerLabel(provider: Provider): string {
  return provider === 'openpay' ? 'Openpay MX' : 'Wompi CO';
}

export function formatAmount(amountCents: number, currency: Currency): string {
  const major = amountCents / 100;
  const locale = currency === 'MXN' ? 'es-MX' : 'es-CO';
  return new Intl.NumberFormat(locale, {
    style: 'currency',
    currency,
    minimumFractionDigits: currency === 'MXN' ? 2 : 0,
    maximumFractionDigits: 2,
  }).format(major);
}

export function formatTimestamp(iso: string): string {
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) {
    return iso;
  }
  return new Intl.DateTimeFormat('es-PE', {
    dateStyle: 'short',
    timeStyle: 'medium',
  }).format(date);
}

export function generateIdempotencyKey(country: Country): string {
  const suffix =
    typeof globalThis.crypto?.randomUUID === 'function'
      ? globalThis.crypto.randomUUID().slice(0, 8)
      : Math.random().toString(16).slice(2, 10);
  return `ui-${country.toLowerCase()}-${suffix}`;
}

export function generateEventId(prefix: string): string {
  const suffix =
    typeof globalThis.crypto?.randomUUID === 'function'
      ? globalThis.crypto.randomUUID().slice(0, 8)
      : Math.random().toString(16).slice(2, 10);
  return `${prefix}_${suffix}`;
}
