const encoder = new TextEncoder();

function toHex(buffer: ArrayBuffer): string {
  const bytes = new Uint8Array(buffer);
  let out = '';
  for (const byte of bytes) {
    out += byte.toString(16).padStart(2, '0');
  }
  return out;
}

function getSubtleCrypto(): SubtleCrypto {
  const subtle = globalThis.crypto?.subtle;
  if (!subtle) {
    throw new Error('Web Crypto API is unavailable. Open the UI on http://localhost or HTTPS.');
  }
  return subtle;
}

/**
 * Computes the lowercase hex HMAC-SHA256 signature expected by Openpay's
 * `X-Openpay-Signature` header in the Go backend (`openpay.SignPayload`).
 * DEMO ONLY: never hold real webhook secrets in a browser app.
 */
export async function signOpenpayPayload(rawBody: string, webhookSecret: string): Promise<string> {
  const subtle = getSubtleCrypto();
  const key = await subtle.importKey(
    'raw',
    encoder.encode(webhookSecret),
    { name: 'HMAC', hash: 'SHA-256' },
    false,
    ['sign'],
  );
  const sig = await subtle.sign('HMAC', key, encoder.encode(rawBody));
  return toHex(sig);
}

/**
 * Computes Wompi's SHA-256 event checksum matching the Go backend (`wompi.ComputeChecksum`):
 * SHA256(concat(signature.properties values) + timestamp + events_secret).
 * DEMO ONLY: never hold real events secrets in a browser app.
 */
export async function computeWompiChecksum(
  values: ReadonlyArray<string | number | boolean>,
  timestamp: number,
  eventsSecret: string,
): Promise<string> {
  const subtle = getSubtleCrypto();
  const canonical = `${values.map(String).join('')}${timestamp}${eventsSecret}`;
  const digest = await subtle.digest('SHA-256', encoder.encode(canonical));
  return toHex(digest);
}
