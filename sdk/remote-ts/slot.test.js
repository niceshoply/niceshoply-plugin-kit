// spec: UC-PLUGINKIT-005
import test from 'node:test';
import assert from 'node:assert/strict';
import { requestSlotSessionToken } from './index.js';

function fakeWindow() {
  const listeners = new Set();
  const sent = [];
  return {
    sent,
    parent: { postMessage: (message, origin) => sent.push({ message, origin }) },
    addEventListener: (_type, listener) => listeners.add(listener),
    removeEventListener: (_type, listener) => listeners.delete(listener),
    emit: (event) => [...listeners].forEach((listener) => listener(event)),
  };
}

test('requestSlotSessionToken validates origin and returns token', async () => {
  const windowLike = fakeWindow();
  const pending = requestSlotSessionToken({ windowLike, hostOrigin: 'https://shop.example.com', slot: 'order.details.card', resourceId: 'order-1' });
  const request = windowLike.sent[0];
  assert.equal(request.origin, 'https://shop.example.com');
  windowLike.emit({ origin: 'https://attacker.example', data: { type: 'niceshoply.slot-session.response', requestId: request.message.requestId, sessionToken: 'wrong' } });
  windowLike.emit({ origin: 'https://shop.example.com', data: { type: 'niceshoply.slot-session.response', requestId: request.message.requestId, sessionToken: 'short-lived-session' } });
  assert.equal(await pending, 'short-lived-session');
});
