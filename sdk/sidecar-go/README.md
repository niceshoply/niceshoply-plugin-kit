# Sidecar Go SDK

以 stdlib `net/http` 实现 Sidecar RPC v1 的 `Health`、`InvokeHook`、`DeliverEvent`、`Shutdown` JSON 结构、客户端、服务端和错误码映射。

默认路由形如 `POST /sidecar.v1.SidecarExtension/InvokeHook`。`TokenValidator` 用于接入 Supervisor 短期令牌校验；示例测试覆盖正常调用和 `PERMISSION_DENIED`。生产部署仍须由 Supervisor 实施资源限制、网络 allowlist、熔断和 Kill Switch。
