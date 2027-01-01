# 功能规格：Plugin Kit v0.1 扩展开发工具链

- 需求 ID：`REQ-PKIT-001`～`REQ-PKIT-007`、`REQ-PKIT-010`
- 所属系统：`niceshoply-plugin-kit` / `niceshoply-plugin-kit/`
- 状态：Verified（限本文列出的 v0.1 范围）
- 版本：v0.1.0
- 关联契约：Plugin Manifest v1、Events v1、Webhook Signature v1、Sidecar RPC v1、WASM ABI v1、Extension API v1、Plugin Kit MCP v1
- 关联 ADR/TASK：ADR-013、TASK-M2-03、RFC-2027-012 §4.2.4

## 1. 目标与范围

提供单一 Go CLI、三类扩展 SDK、五个模板、声明式自检场景和本地 Mock 宿主。成功度量：五个模板均可生成并通过 `validate/test`；制品可完成打包、Ed25519 签名、验签和本地 Registry 发布；Mock Webhook 可被 Go SDK 验签；Go/Node 自动化测试通过。

## 2. 非目标

不运行生产扩展，不连接真实 Market/公网 Registry，不提供真实公网隧道，不执行真实支付，不在本期编译 Rust/WASM，不实现完整 wazero 沙箱或生产 Extension Supervisor。共享 `contracts/` 只读；本仓库内嵌契约快照用于独立构建。

## 3. CLI 命令

| 命令 | 行为 | 失败退出码 |
|---|---|---|
| `create <template> <targetDir>` | 生成五种官方模板；支持 `--id/--name/--vendor`；拒绝非空目录 | 1 |
| `validate <dir> [--json]` | JSON Schema + 语义 + 模板文件检查，错误含字段路径 | 1 |
| `test <dir>` | 先 validate，再执行 `tests/scenarios.json` 中 manifest/webhook/permission 场景 | 1 |
| `package <dir> [--out DIR]` | 校验后生成确定性 ZIP 与 `<id>-<version>.manifest.json` | 1 |
| `keygen [--out PREFIX]` | 生成 Ed25519 PKCS#8 私钥和 PKIX 公钥 | 1 |
| `sign <artifact> --key FILE` | 生成 `<artifact>.sig` JSON | 1 |
| `verify <artifact> --pub FILE` | 重算 SHA-256，检查发布清单（存在时）和 Ed25519 签名 | 1 |
| `publish <artifact> --registry DIR` | 仅复制到本地目录并更新 `index.json` | 1 |
| `dev <dir> [--port P]` | 启动 `127.0.0.1` Mock 宿主 | 1 |
| `dev <dir> --tunnel` | 明确报“未配置隧道（REQ-PKIT-009 未实现）” | 1 |
| `mcp` | 启动本地 stdio MCP 服务（逐行 JSON-RPC 2.0；9 个工具、2 个资源；详见 `mcp-server.md`） | 1 |

`--help` 返回命令帮助；`--version` 返回 `0.1.0`。

## 4. Manifest 校验规则映射

以 `internal/manifest/schema/plugin.schema.json`（共享契约原样快照）执行 Draft 2020-12 校验，再补充以下语义：

- 展示字段禁止 HTML；Remote OAuth URL/entry 必须为 HTTPS，`oauth.scopes ⊆ capabilities`。
- Sidecar 额外强制 `healthcheck/timeoutMs/resources/network`；空 `network: []` 表示禁止出站。
- WASM 强制 `limits`，禁止 network；`module.wasm` 或 `src/lib.rs` 至少存在一个。
- Hook 名称映射到对应 capability；v1 仅支持 sync，Sidecar 上限 2000ms，WASM 同时受 500ms 限制。
- Webhook topic 必须存在于事件清单且 `eventVersion=1`，并申请 `webhooks:subscribe`。
- Admin Slot、Theme Extension、KV/Records/Object 数据声明必须匹配相应 capability。
- Remote 检查常见源码入口；Sidecar 检查 Dockerfile 或相对可执行文件；所有文件检查禁止目录穿越。

## 5. 制品与签名格式

ZIP 使用排序文件列表与固定时间戳；排除 `.git/node_modules/dist/build` 和符号链接。发布清单记录 `id/version/runtime/artifact/checksum/files[{path,size,sha256}]`。`checksum` 格式为 `sha256:<lowercase hex>`，针对 ZIP 原始字节。

签名文件为 JSON：`algorithm=Ed25519`、`artifact`、`checksum`、`signature(base64)`。签名覆盖 ZIP 原始字节；篡改 ZIP 后 checksum 与签名验证均失败。Remote App 的 ZIP 用作开发发布清单载体，生产 Market 审核仍是必要步骤，不能把本地签名等同于市场上架。

## 6. Mock 宿主

- `POST /__mock/install`：生成并记录一次性授权 code，返回携带 `code/state` 的 OAuth 回调 URL，不访问外网。
- `POST /__mock/webhook`：生成事件信封和七个契约请求头，签名投递到声明或请求覆盖的 Webhook 地址。为避免任务外网络访问，只允许 HTTP(S) loopback target。
- `POST /__mock/lifecycle`：模拟 enable/disable/upgrade/uninstall 合法状态迁移。
- `GET /__mock/health`：返回插件 ID、健康状态和生命周期。

## 7. SDK 与模板

- `sdk/remote-go`：Webhook 签名/验签、密钥轮换、重放窗口、去重接口、OAuth code+PKCE 交换、scoped client。
- `sdk/remote-ts`：同名 Webhook 能力、内存去重、Admin Slot postMessage session token；`node --test` 可验证。
- `sdk/sidecar-go`：Health/InvokeHook/DeliverEvent/Shutdown JSON RPC 类型、HTTP client/server、错误码和 token validator。
- `sdk/wasm-rust`：Rust ABI `alloc/dealloc/invoke` 探针及 64 KiB 输出限制，仅源码交付。
- 模板：`remote-notify`、`remote-payment`、`sidecar-payment`、`admin-slot`、`wasm-fee`，均含合法 Manifest、最小示例、README 和 fixtures/scenarios。

## 8. 限制与未实现项

1. `dev --tunnel`（REQ-PKIT-009）未实现，不伪造隧道地址。
2. `publish` 只写本地 Registry，无 Market API、认证、审核或网络发布。
3. Rust 构建、WASM 二进制验证和 wazero 资源隔离不在当前验证环境执行。
4. Sidecar/WASM 生产 Supervisor、真实超时/崩溃隔离和远程 OAuth token 服务由主运行时负责；本仓库提供开发协议与 Mock。
5. 内存事件去重仅用于开发；生产消费端必须使用共享持久存储并保留至少 24 小时。

## 9. MCP 服务（REQ-PKIT-010）

`plugin-kit mcp` 在本地 stdio 上提供 MCP（Model Context Protocol）服务（`internal/mcp`）：逐行 JSON-RPC 2.0，日志只写 stderr；协议版本 `2025-03-26`/`2025-06-18`/`2025-11-25`（默认 `2025-11-25`）；方法 `initialize`、`notifications/*`、`ping`、`tools/list`、`tools/call`、`resources/list`、`resources/read`；9 个工具（`list_templates`、`create_plugin`、`validate_plugin`、`test_plugin`、`package_plugin`、`sign_artifact`、`verify_artifact`、`publish_artifact`、`keygen`）与 2 个资源（`plugin-kit://spec/manifest-schema`、`plugin-kit://docs/usage`）与契约 `contracts/mcp/niceshoply-plugin-kit-mcp-v1.yaml` 逐字对齐；本地写工具按契约豁免 `confirm`。完整规则见 `mcp-server.md` 与 `UC-PKIT-010`。
