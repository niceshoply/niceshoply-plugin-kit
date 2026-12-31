# Remote App SDK（TypeScript/Node）

零运行时依赖的 Node ESM 包，提供 Webhook HMAC 验签、±300 秒重放窗口、事件 ID 去重，以及 Admin Slot `postMessage` 短期会话令牌请求。

```sh
node --test
```

`requestSlotSessionToken` 要求显式传入商城来源（origin），拒绝其他来源的响应；不会读取或共享商城 Cookie。浏览器构建工具可直接打包 `index.js`，Node 专用 Webhook 函数依赖 `node:crypto`。
