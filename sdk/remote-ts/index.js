import { createHmac, timingSafeEqual } from 'node:crypto';
import { randomUUID } from 'node:crypto';

export function signWebhook(secret, timestamp, rawBody) {
  const body = Buffer.isBuffer(rawBody) ? rawBody : Buffer.from(rawBody, 'utf8');
  const digest = createHmac('sha256', Buffer.from(secret, 'utf8'))
    .update(`${timestamp}.`, 'utf8').update(body).digest('hex');
  return `v1=${digest}`;
}

export function verifyWebhookSignature({ secret, timestamp, signature, rawBody, now = Math.floor(Date.now() / 1000), replayWindowSeconds = 300 }) {
  const ts = Number(timestamp);
  if (!Number.isSafeInteger(ts)) return false;
  const providedValues = String(signature).split(',').map((value) => value.trim()).filter((value) => value.startsWith('v1='));
  const secrets = Array.isArray(secret) ? secret : [secret];
  let signatureValid = false;
  for (const candidate of providedValues) {
    let provided;
    try { provided = Buffer.from(candidate.slice(3), 'hex'); } catch { continue; }
    if (provided.length !== 32 || candidate.slice(3) !== candidate.slice(3).toLowerCase()) continue;
    for (const key of secrets) {
      const expected = Buffer.from(signWebhook(key, ts, rawBody).slice(3), 'hex');
      if (provided.length === expected.length && timingSafeEqual(provided, expected)) signatureValid = true;
    }
  }
  if (!signatureValid) return false;
  return Math.abs(Number(now) - ts) <= replayWindowSeconds;
}

export class MemoryEventDeduplicator {
  #seen = new Map();
  constructor(ttlMs = 24 * 60 * 60 * 1000) { this.ttlMs = Math.max(ttlMs, 24 * 60 * 60 * 1000); }
  checkAndMark(eventId, now = Date.now()) {
    if (!eventId) throw new TypeError('eventId is required');
    for (const [id, expiresAt] of this.#seen) if (now >= expiresAt) this.#seen.delete(id);
    if (this.#seen.has(eventId)) return true;
    this.#seen.set(eventId, now + this.ttlMs);
    return false;
  }
}

export function verifyWebhookEvent({ headers, rawBody, secret, now, deduplicator }) {
  const timestamp = headers['x-niceshoply-timestamp'];
  if (!verifyWebhookSignature({ secret, timestamp, signature: headers['x-niceshoply-signature'], rawBody, now })) {
    return { accepted: false, reason: 'INVALID_SIGNATURE_OR_TIMESTAMP' };
  }
  const envelope = JSON.parse(Buffer.isBuffer(rawBody) ? rawBody.toString('utf8') : rawBody);
  if (envelope.id !== headers['x-niceshoply-event-id'] || envelope.type !== headers['x-niceshoply-event-type']) {
    return { accepted: false, reason: 'EVENT_HEADER_MISMATCH' };
  }
  if (deduplicator?.checkAndMark(envelope.id, Number(now) * 1000)) {
    return { accepted: true, duplicate: true };
  }
  return { accepted: true, duplicate: false };
}

// The host page and iframe must agree on an exact HTTPS origin; cookies are never shared.
export function requestSlotSessionToken({ windowLike, hostOrigin, resourceId, slot, timeoutMs = 3000 }) {
  if (!windowLike || !hostOrigin || !slot) return Promise.reject(new TypeError('windowLike, hostOrigin and slot are required'));
  const requestId = randomUUID();
  return new Promise((resolve, reject) => {
    const timer = setTimeout(() => { cleanup(); reject(new Error('SLOT_SESSION_TIMEOUT')); }, timeoutMs);
    const onMessage = (event) => {
      if (event.origin !== hostOrigin || event.data?.type !== 'niceshoply.slot-session.response' || event.data?.requestId !== requestId) return;
      cleanup();
      if (event.data.error) reject(new Error(event.data.error));
      else resolve(event.data.sessionToken);
    };
    const cleanup = () => { clearTimeout(timer); windowLike.removeEventListener('message', onMessage); };
    windowLike.addEventListener('message', onMessage);
    windowLike.parent.postMessage({ type: 'niceshoply.slot-session.request', requestId, slot, resourceId }, hostOrigin);
  });
}
