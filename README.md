# niceshoply-plugin-kit

NiceShoply 插件开发工具链 v0.1.0：Go CLI、Remote Go/Node SDK、Sidecar Go SDK、WASM Rust 探针、五个扩展模板和本地 Mock 宿主。遵循 Plugin Manifest v1 与 ADR-013。

## 快速开始

```powershell
# 在 Go 1.26 环境构建
go build ./cmd/niceshoply-plugin-kit

niceshoply-plugin-kit create remote-notify my-notify --id com.example.notify
niceshoply-plugin-kit validate my-notify --json
niceshoply-plugin-kit test my-notify
niceshoply-plugin-kit package my-notify --out dist
niceshoply-plugin-kit keygen --out release
niceshoply-plugin-kit sign dist/com.example.notify-1.0.0.zip --key release.key
niceshoply-plugin-kit verify dist/com.example.notify-1.0.0.zip --pub release.pub
niceshoply-plugin-kit publish dist/com.example.notify-1.0.0.zip --registry registry
niceshoply-plugin-kit dev my-notify --port 8787
niceshoply-plugin-kit mcp
```

模板：`remote-notify`、`remote-payment`、`sidecar-payment`、`admin-slot`、`wasm-fee`。目标目录必须为空。制品签名使用 Ed25519；私钥不得提交。

## Mock 宿主

默认仅监听 loopback：

- `POST /__mock/install`：记录 OAuth 安装 code 并返回回调 URL。
- `POST /__mock/webhook`：发送带契约 HMAC 头的 Mock 事件；target 仅限 loopback。
- `POST /__mock/lifecycle`：模拟启停、升级和卸载。
- `GET /__mock/health`：健康检查。

`dev --tunnel` 明确返回未实现错误（REQ-PKIT-009）。`publish` 仅操作本地目录，不执行网络发布。

## MCP 服务

`niceshoply-plugin-kit mcp` 在本地 stdio 上启动 MCP（Model Context Protocol）服务，供 AI 编程代理调用：stdin 每行一条 JSON-RPC 2.0 消息，stdout 每行一条响应，日志只写 stderr；无鉴权、无网络监听。

- 协议版本：`2025-03-26`、`2025-06-18`、`2025-11-25`（`initialize` 回显受支持的请求版本，缺失或不受支持时返回 `2025-11-25`）。
- 工具（9 个）：`list_templates`、`create_plugin`、`validate_plugin`、`test_plugin`、`package_plugin`、`sign_artifact`、`verify_artifact`、`publish_artifact`、`keygen`。本地写工具在开发者工作区内操作，不要求 `confirm` 参数。
- 资源（2 个）：`plugin-kit://spec/manifest-schema`、`plugin-kit://docs/usage`。
- 契约：`niceshoply-shared/contracts/mcp/niceshoply-plugin-kit-mcp-v1.yaml`（RFC-2027-012 §4.2.4）；完整说明见 `docs/spec/features/mcp-server.md`。

接入示例（MCP stdio 客户端配置）：

```json
{
  "mcpServers": {
    "niceshoply-plugin-kit": { "command": "niceshoply-plugin-kit", "args": ["mcp"] }
  }
}
```

## 验证

```powershell
& "..\.agents\verify-go.ps1" -Repo niceshoply-plugin-kit
node --test "sdk/remote-ts/webhook.test.js" "sdk/remote-ts/slot.test.js"
```

Rust/WASM 构建不在当前验证范围。完整规则、制品格式和限制见 `docs/spec/features/plugin-kit.md`。

## 许可证

本仓库以 [Apache License 2.0](LICENSE) 开源（Copyright 2026 NiceShoply）。可自由使用、修改、分发与自托管；分发或派生时请遵守 Apache-2.0 的版权与 NOTICE 要求。代码开源不代表可使用 NiceShoply 名称、Logo 或官方认证标识。

## 贡献与治理

- 参与贡献：[CONTRIBUTING.md](CONTRIBUTING.md)
- 安全披露：[SECURITY.md](SECURITY.md)（请通过私密渠道报告漏洞）
- 许可证：Apache-2.0（见 [LICENSE](LICENSE)）
- 发布：发布检查清单与 SBOM/校验和/签名工具位于共享仓库 `niceshoply-shared/tools/release/`（`RELEASE_CHECKLIST.md`、`sbom.sh`、`checksums.sh`）。
