import { createHmac, createHash } from 'node:crypto';
import { describe, expect, it } from 'vitest';
import { computeWompiChecksum, signOpenpayPayload } from '../lib/crypto';

describe('webhook crypto signers (parity with Go backend)', () => {
  it('computes exact HMAC-SHA256 hex for Openpay X-Openpay-Signature', async () => {
    const body = '{"id":"evt_1","type":"charge.succeeded","transaction":{"id":"op_mx_abc","status":"completed"}}';
    const secret = 'whsec_mock_openpay';

    const expected = createHmac('sha256', secret).update(body).digest('hex');
    const actual = await signOpenpayPayload(body, secret);

    expect(actual).toBe(expected);
  });

  it('computes exact SHA-256 checksum for Wompi events', async () => {
    const txId = 'wmp_co_xyz';
    const status = 'APPROVED';
    const amountInCents = 12000000;
    const timestamp = 1735000000;
    const secret = 'test_events_mock_wompi';

    const expected = createHash('sha256')
      .update(`${txId}${status}${amountInCents}${timestamp}${secret}`)
      .digest('hex');
    const actual = await computeWompiChecksum([txId, status, amountInCents], timestamp, secret);

    expect(actual).toBe(expected);
  });
});
