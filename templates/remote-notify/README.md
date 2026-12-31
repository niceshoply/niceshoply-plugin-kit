# __PLUGIN_NAME__

Remote App 通知示例。开发机可用 `go run main.go` 启动，默认监听 `127.0.0.1:8080`；通过 `PORT` 修改。

- `GET /healthz`：健康检查。
- `GET /oauth/authorize`：记录 Mock OAuth `code/state`，不伪造真实令牌。
- `POST /webhooks/order-paid`：验证 `timestamp.rawBody` 的 HMAC-SHA256、300 秒窗口和事件头。

生产部署前将 `plugin.json` 的 `https://app.example.com` 替换为实际 HTTPS 域名，并使用可轮换的高熵 Webhook 密钥。示例内存去重只用于单进程开发，生产应使用保留至少 24 小时的共享存储。
