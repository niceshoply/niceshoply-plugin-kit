# Remote App Go SDK

- `Sign` / `VerifyWebhookSignature`：对 `timestamp + "." + rawBody` 计算并常量时间校验 HMAC-SHA256，支持逗号分隔轮换签名与 ±300 秒窗口。
- `VerifyEvent` / `MemoryDeduplicator`：校验事件头和信封一致，按事件 ID 去重；生产需换成至少保留 24 小时的共享持久实现。
- `ExchangeAuthorizationCode`：OAuth2 授权码 + PKCE 令牌交换。
- `ScopedClient`：本地检查 scope 后携带 Bearer token 调用 Extension API，越权返回 `AUTH_INSUFFICIENT_SCOPE`。
