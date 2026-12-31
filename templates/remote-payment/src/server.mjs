import http from 'node:http';
import crypto from 'node:crypto';

const port = Number(process.env.PORT || 8080);
const secret = process.env.NICESHOPLY_WEBHOOK_SECRET || 'whsec_local_mock_do_not_use';
const events = new Set();

function json(res, status, value) {
  res.writeHead(status, { 'content-type': 'application/json' });
  res.end(JSON.stringify(value));
}
function verify(req, body) {
  const timestamp = req.headers['x-niceshoply-timestamp'];
  const expected = 'v1=' + crypto.createHmac('sha256', secret).update(`${timestamp}.`).update(body).digest('hex');
  const provided = String(req.headers['x-niceshoply-signature'] || '').split(',').map((v) => v.trim());
  const valid = provided.some((value) => value.length === expected.length && crypto.timingSafeEqual(Buffer.from(value), Buffer.from(expected)));
  return valid && Math.abs(Math.floor(Date.now() / 1000) - Number(timestamp)) <= 300;
}

const server = http.createServer((req, res) => {
  const url = new URL(req.url, 'http://localhost');
  if (req.method === 'GET' && url.pathname === '/healthz') return json(res, 200, { status: 'ok', sandbox: true });
  if (req.method === 'GET' && url.pathname === '/oauth/authorize') return json(res, 200, { status: 'installed', code: url.searchParams.get('code'), state: url.searchParams.get('state') });
  if (req.method === 'POST' && url.pathname === '/payments/create') return json(res, 201, { provider: 'sandbox', paymentId: crypto.randomUUID(), status: 'pending', sandbox: true });
  if (req.method === 'POST' && url.pathname === '/payments/refund') return json(res, 200, { provider: 'sandbox', refundId: crypto.randomUUID(), status: 'succeeded', sandbox: true });
  if (req.method === 'POST' && url.pathname === '/webhooks/payment-succeeded') {
    const chunks = [];
    req.on('data', (chunk) => chunks.push(chunk));
    req.on('end', () => {
      const body = Buffer.concat(chunks);
      if (!verify(req, body)) return json(res, 401, { error: 'invalid signature or timestamp' });
      const event = JSON.parse(body.toString('utf8'));
      if (event.id !== req.headers['x-niceshoply-event-id'] || event.type !== req.headers['x-niceshoply-event-type']) return json(res, 400, { error: 'event header mismatch' });
      const duplicate = events.has(event.id);
      events.add(event.id);
      return json(res, 200, { accepted: true, duplicate });
    });
    return;
  }
  json(res, 404, { error: 'not found' });
});
server.listen(port, '127.0.0.1', () => console.log(`remote payment sandbox listening on 127.0.0.1:${port}`));
