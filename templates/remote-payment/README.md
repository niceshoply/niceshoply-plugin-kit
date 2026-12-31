# __PLUGIN_NAME__

零依赖 Node Remote App 支付沙箱示例：`node src/server.mjs`，默认端口 8080。

提供创建支付、退款、健康检查、OAuth 安装记录和 `payment.succeeded` Webhook 验签端点。所有支付结果均为明确标识的沙箱数据，不连接真实资金渠道；生产实现必须增加持久幂等、对账、令牌加密与密钥轮换。
