# __PLUGIN_NAME__

后台订单详情 Slot 示例：`node src/server.mjs` 后访问 `/admin/order-card`。

iframe 页面通过 `postMessage` 请求 `niceshoply.slot-session`，只接受精确匹配的商城 origin，不读取商城 Cookie。本地静态页不代替真实商城授权；部署时需把 Manifest 中的占位 HTTPS 域名替换为实际域名并接入 Extension API。
