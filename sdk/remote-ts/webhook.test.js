// spec: UC-PLUGINKIT-004
import test from 'node:test';
import assert from 'node:assert/strict';
import { signWebhook, verifyWebhookSignature, verifyWebhookEvent, MemoryEventDeduplicator } from './index.js';

test('verifyWebhookSignature accepts valid signatures and rejects tampering and replay', () => {
  const rawBody = JSON.stringify({ id: 'event-1', type: 'order.paid' });
  const signature = signWebhook('whsec_local_test_key_do_not_use', 1798761600, rawBody);
  assert.equal(verifyWebhookSignature({ secret: 'whsec_local_test_key_do_not_use', timestamp: '1798761600', signature, rawBody, now: 1798761600 }), true);
  assert.equal(verifyWebhookSignature({ secret: 'whsec_local_test_key_do_not_use', timestamp: '1798761600', signature, rawBody: rawBody + ' ', now: 1798761600 }), false);
  assert.equal(verifyWebhookSignature({ secret: 'whsec_local_test_key_do_not_use', timestamp: '1798761600', signature, rawBody, now: 1798761901 }), false);
});

test('verifyWebhookEvent deduplicates the same event ID', () => {
  const rawBody = JSON.stringify({ id: 'event-1', type: 'order.paid' });
  const headers = {
    'x-niceshoply-timestamp': '1798761600',
    'x-niceshoply-signature': signWebhook('whsec_local_test_key_do_not_use', 1798761600, rawBody),
    'x-niceshoply-event-id': 'event-1',
    'x-niceshoply-event-type': 'order.paid',
  };
  const deduplicator = new MemoryEventDeduplicator();
  assert.deepEqual(verifyWebhookEvent({ headers, rawBody, secret: 'whsec_local_test_key_do_not_use', now: 1798761600, deduplicator }), { accepted: true, duplicate: false });
  assert.deepEqual(verifyWebhookEvent({ headers, rawBody, secret: 'whsec_local_test_key_do_not_use', now: 1798761600, deduplicator }), { accepted: true, duplicate: true });
});
