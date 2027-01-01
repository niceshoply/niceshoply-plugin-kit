# 功能规格：Plugin Kit MCP 服务（stdio）

- 需求 ID：`REQ-PKIT-010`
- 所属系统/产品目录：`niceshoply-plugin-kit` / `niceshoply-plugin-kit/`
- 状态：Verified
- 版本：v0.1.0
- 负责人/评审人：W85 / lead
- 关联契约：`niceshoply-shared/contracts/mcp/niceshoply-plugin-kit-mcp-v1.yaml`（`niceshoply_plugin_kit_mcp` v1）
- 关联 ADR/RFC/TASK：RFC-2027-012 §4.1、§4.2.4

## 1. 背景与目标

- 用户/业务问题：AI 编程代理开发 NiceShoply 扩展时只能阅读文档手写工程、手动调用 CLI；缺少可被 Agent 直接发现与调用的工具入口。
- 本功能目标：新增 `plugin-kit mcp` 子命令，在本地 stdio 上提供 MCP（Model Context Protocol）服务，暴露 9 个扩展开发工具与 2 个只读资源，复用既有 `internal/{scaffold,manifest,testrunner,artifact}` 实现，不复制业务逻辑。
- 成功度量（可观察）：MCP 客户端可完成 `initialize → tools/list → tools/call`；在临时目录中经 MCP 完成 `create_plugin → validate_plugin → test_plugin → package_plugin → keygen → sign_artifact → verify_artifact → publish_artifact`；协议错误与工具业务错误按契约返回。

## 2. 非目标

- 不做网络监听、鉴权、OAuth、会话管理、SSE 推送与 `sampling`/`roots`/`elicitation`/`logging`/`completions`。
- 不提供远程写工具的 `confirm` 参数（本地 stdio 开发工具按契约豁免）。
- 不做网络发布 / Market 审核（仍由 `publish_artifact` 写本地目录型 Registry）。
- 不实现 `dev --tunnel`（REQ-PKIT-009），不提供插件注册自定义 MCP 工具的扩展机制。

## 3. 角色与权限

| 角色 | 能做什么 | 不能做什么 |
|---|---|---|
| 本地开发者 / AI 编程代理 | 通过 `plugin-kit mcp` 在开发者工作区内创建、校验、自测、打包、签名、验签、发布到本地 Registry | 访问网络、访问其他系统数据、绕过本地文件权限 |

权限点/scope：无（本地 stdio 进程，继承启动用户的文件系统权限；无网络监听、无鉴权）。

## 4. 传输与协议

- 启动方式：`plugin-kit mcp`（`internal/cli/cli.go` 中 `case "mcp"` 调用 `mcp.Serve(os.Stdin, os.Stdout, os.Stderr)`）。
- 传输：逐行 JSON-RPC 2.0（newline-delimited JSON-RPC）；stdin 每行一条消息，stdout 每行一条响应（UTF-8，无内嵌换行）；日志只写 stderr，绝不向 stdout 写非 JSON 内容。空行与通知不产生输出。
- 协议版本：支持 `2025-03-26`、`2025-06-18`、`2025-11-25`；`initialize` 回显客户端请求的受支持版本，缺失或不受支持时返回 `2025-11-25`。
- `initialize` 结果：`protocolVersion`、`capabilities: {tools: {listChanged: false}, resources: {subscribe: false, listChanged: false}}`、`serverInfo: {name: "niceshoply-plugin-kit", version: "0.1.0"}`、中文 `instructions`。
- 方法：`initialize`、`notifications/*`（无 `id`，不输出响应）、`ping`（返回 `{}`）、`tools/list`、`tools/call`、`resources/list`、`resources/read`。
- 批量请求（JSON 数组）→ `-32600`；非 `"2.0"`、缺 `method`、非对象 JSON → `-32600`；未知方法 → `-32601`；解析失败 → `-32700`；内部错误 → `-32603`。

## 5. 工具

工具 `name`/`title`/`description`/`annotations`（`title`、`readOnlyHint`、`destructiveHint`、`idempotentHint`、`openWorldHint`）/`inputSchema` 与契约逐字一致；所有 `inputSchema` 为 `type: object` 且 `additionalProperties: false`；本地 stdio 工具不含 `confirm` 参数。参数严格解码（拒绝未知字段、类型错误、缺必填与空必填）。

| 工具 | 只读 | 幂等 | 必填参数 | 可选参数 | 复用实现 |
|---|---|---|---|---|---|
| `list_templates` | 是 | 是 | — | — | `scaffold.Names` |
| `create_plugin` | 否 | 否 | `template`（枚举 `admin-slot`/`remote-notify`/`remote-payment`/`sidecar-payment`/`wasm-fee`）、`target_dir` | `id`、`name`、`vendor` | `scaffold.Create` |
| `validate_plugin` | 是 | 是 | `dir` | — | `manifest.NewValidator().ValidateDir` |
| `test_plugin` | 是 | 是 | `dir` | — | `testrunner.Run` |
| `package_plugin` | 否 | 否 | `dir` | `out` | `artifact.Package` |
| `sign_artifact` | 否 | 是 | `artifact`、`key` | — | `artifact.Sign` |
| `verify_artifact` | 是 | 是 | `artifact`、`pub` | — | `artifact.Verify` |
| `publish_artifact` | 否 | 否 | `artifact`、`registry` | — | `artifact.Publish` |
| `keygen` | 否 | 否 | — | `out_prefix`（默认 `niceshoply-plugin`） | `artifact.Keygen` |

工具结果信封：`result: {content: [{type: "text", text: "<JSON 文本>"}], isError?: true}`。

- 成功：`text` 为结构化结果 JSON，例如 `list_templates → {"templates":[...]}`、`validate_plugin → {"valid":true,"errors":[],"warnings":[]}`、`package_plugin → {"artifact","manifest","checksum","id","version","runtime"}`、`keygen → {"private","public"}`。
- 业务失败：`isError: true`，`text` 为 `{"error":{"code":"VALIDATION_FAILED|NOT_FOUND|INTERNAL_ERROR","message":"..."}}`。`create_plugin` 的 `template` 不属于 `scaffold.Names` 属于参数错误（JSON-RPC `-32602`），不是业务失败。

## 6. 资源

| URI | name | title | mimeType | 内容来源 |
|---|---|---|---|---|
| `plugin-kit://spec/manifest-schema` | `manifest-schema` | Plugin Manifest JSON Schema v1 | `application/schema+json` | `internal/manifest/schema/plugin.schema.json`（`manifest.SchemaJSON()`） |
| `plugin-kit://docs/usage` | `usage` | Plugin Kit 使用说明 | `text/markdown` | `internal/mcp/usage.md`（go:embed，覆盖 create→validate→test→package→sign→verify→publish 工作流） |

`resources/read` 返回 `{"contents":[{"uri","mimeType","text"}]}`；未知 URI、缺少 `uri` 或未知字段固定返回 JSON-RPC `-32602`。

## 7. 错误码映射

| 场景 | 返回 |
|---|---|
| JSON 解析失败 | JSON-RPC `-32700`（id `null`） |
| 非 `"2.0"` / 缺 `method` / 非对象 / 批量数组 | JSON-RPC `-32600` |
| 未知方法 | JSON-RPC `-32601` |
| 未知工具、未知资源 URI、未知字段、类型错误、缺必填、空字符串必填、未知模板 | JSON-RPC `-32602` |
| 未预期内部错误 / panic | JSON-RPC `-32603`（日志写 stderr） |
| Manifest 校验不通过、自测失败、目录非空、非法插件 ID、签名/checksum 不匹配、密钥格式错误、密钥文件已存在 | 工具结果 `isError: true`，`code: "VALIDATION_FAILED"` |
| 扩展目录 / plugin.json / 制品 / 密钥 / 签名 / 发布清单不存在 | 工具结果 `isError: true`，`code: "NOT_FOUND"` |
| 其他文件系统 IO 错误 | 工具结果 `isError: true`，`code: "INTERNAL_ERROR"` |

## 8. 实现结构

- `internal/mcp/server.go`：stdio 逐行帧处理、JSON-RPC 2.0 解析/编码、`initialize` 版本协商、`ping`、方法分发与 panic 恢复。
- `internal/mcp/tools.go`：9 个工具定义（与契约逐字一致）与调用处理；严格参数解码；复用 `scaffold`/`manifest`/`testrunner`/`artifact`。
- `internal/mcp/resources.go` + `internal/mcp/usage.md`：2 个资源定义与读取。
- `internal/buildinfo/buildinfo.go`：CLI 与 MCP 共用版本号（`cli.Version == serverInfo.version == "0.1.0"`）。
- `internal/manifest/validator.go`：新增只读访问器 `SchemaJSON()` 供 MCP Schema 资源使用。
- `internal/cli/cli.go`：注册 `mcp` 子命令（`mcp --help` 输出用法；未知参数报错退出码 1）；`--help`/`--version` 行为不变。

## 9. 验收标准

| 用例 ID | Given | When | Then | 测试文件/名称 | 状态 |
|---|---|---|---|---|---|
| UC-PKIT-010 | stdio MCP 服务与三版本协议支持 | 执行 initialize、tools/list、tools/call、resources/list、resources/read 及错误输入 | 版本协商、9 工具契约一致、全链路工具成功、错误码与资源行为符合契约、通知无输出、stdout 仅 JSON | `internal/mcp/handler_test.go`（见 UC-PKIT-010）、`internal/cli/cli_test.go#TestMCPSubcommand` | passing |

## 10. 测试与证据

- 单元测试：`internal/mcp/handler_test.go`（`TestInitializeProtocolNegotiation`、`TestToolsListMatchesContract`、`TestToolsCallListTemplates`、`TestToolsCallWorkflowCreateValidateTestPackage`、`TestToolsCallSignVerifyPublishKeygen`、`TestToolsCallParamErrors`、`TestToolsCallBusinessErrors`、`TestJSONRPCErrorsAndNotifications`、`TestResourcesListAndRead`、`TestServeFramingOnlyJSONOnStdout`）。
- CLI 接线：`internal/cli/cli_test.go#TestMCPSubcommand`（`--help` 含 `mcp`、`mcp --help`、`mcp --unknown` 退出码 1、`mcp` 经 stdin/stdout 完成 ping 且通知无输出）。
- 命令：`../.agents/verify-go.ps1 -Repo niceshoply-plugin-kit`（gofmt/build/vet/test）。

## 11. 未解决问题

| 问题 | 负责人 | 截止时间 |
|---|---|---|
| MCP OAuth / 远程传输不适用于本地 stdio 工具 | — | 不适用 |
| `publish_artifact` 仅本地 Registry，无 Market 网络发布（DEBT-PKIT-003） | Plugin Kit + Market | v0.2 |
