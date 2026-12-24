import { describe, expect, it } from 'vitest';
import { currencyForCountry, providerForCountry, providerLabel } from '../lib/format';

describe('format helpers', () => {
  it('maps country to canonical currency and gateway provider', () => {
    expect(currencyForCountry('MX')).toBe('MXN');
    expect(currencyForCountry('CO')).toBe('COP');
    expect(providerForCountry('MX')).toBe('openpay');
    expect(providerForCountry('CO')).toBe('wompi');
    expect(providerLabel('openpay')).toBe('Openpay MX');
    expect(providerLabel('wompi')).toBe('Wompi CO');
  });
});
