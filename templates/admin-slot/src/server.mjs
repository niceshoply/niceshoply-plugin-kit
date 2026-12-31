import http from 'node:http';

const port = Number(process.env.PORT || 8080);
const page = `<!doctype html><html lang="zh-CN"><meta charset="utf-8"><title>__PLUGIN_NAME__</title>
<body><main><h1>订单扩展卡片</h1><p id="status">正在请求短期会话令牌…</p></main>
<script>
const hostOrigin = new URLSearchParams(location.search).get('hostOrigin') || 'https://shop.example.com';
const requestId = crypto.randomUUID();
addEventListener('message', (event) => {
  if (event.origin !== hostOrigin || event.data?.type !== 'niceshoply.slot-session.response' || event.data?.requestId !== requestId) return;
  document.querySelector('#status').textContent = event.data.error ? '会话获取失败：' + event.data.error : '已收到短期会话（不在页面显示令牌）';
});
parent.postMessage({type:'niceshoply.slot-session.request',requestId,slot:'order.details.card',resourceId:'mock-order'}, hostOrigin);
</script></body></html>`;
http.createServer((req, res) => {
  if (req.url === '/healthz') { res.writeHead(200, {'content-type':'application/json'}); return res.end('{"status":"ok"}'); }
  if (req.url?.startsWith('/admin/order-card')) { res.writeHead(200, {'content-type':'text/html; charset=utf-8','content-security-policy':"default-src 'self'; script-src 'unsafe-inline'; frame-ancestors https://shop.example.com"}); return res.end(page); }
  res.writeHead(404); res.end();
}).listen(port, '127.0.0.1', () => console.log(`admin slot listening on 127.0.0.1:${port}`));
