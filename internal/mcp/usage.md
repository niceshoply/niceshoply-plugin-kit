# NiceShoply Plugin Kit MCP 使用说明

`plugin-kit mcp` 在本地 stdio 上提供 MCP（Model Context Protocol）服务：stdin 每行一条 JSON-RPC 2.0 消息，stdout 每行一条响应，日志只写 stderr。无鉴权、无网络监听；所有工具只操作开发者本地工作区。

## 1. 协议

- 传输：逐行 JSON-RPC 2.0（newline-delimited JSON-RPC），UTF-8，无内嵌换行。
- 协议版本：`2025-03-26`、`2025-06-18`、`2025-11-25`；`initialize` 回显客户端请求的受支持版本，缺失或不受支持时返回 `2025-11-25`。
- 方法：`initialize`、`notifications/*`（无 `id`，不输出响应）、`ping`、`tools/list`、`tools/call`、`resources/list`、`resources/read`。
- 能力声明：`tools: {listChanged: false}`、`resources: {subscribe: false, listChanged: false}`。
- 工具结果：`result: {content: [{type: "text", text: "<JSON 文本>"}], isError?: true}`。成功时 `text` 为结构化结果 JSON；业务失败返回 `isError: true` 且 `text` 为 `{"error":{"code":"VALIDATION_FAILED|NOT_FOUND|INTERNAL_ERROR","message":"..."}}`。
- 协议错误使用 JSON-RPC error：`-32700` JSON 解析失败；`-32600` 非 `"2.0"`、缺 `method` 或批量数组；`-32601` 未知方法；`-32602` 未知工具、参数非法（未知字段、类型错误、缺少必填）或未知资源 URI；`-32603` 内部错误。参数严格解码，拒绝未知字段。

## 2. 标准工作流

create → validate → test → package → sign → verify → publish

1. `list_templates`：查看可用模板（`remote-notify`、`remote-payment`、`sidecar-payment`、`admin-slot`、`wasm-fee`）。
2. `create_plugin`：`{"template":"remote-notify","target_dir":"./my-notify","id":"com.example.notify"}` 生成扩展工程（plugin.json、配置 Schema、示例代码、测试夹具）。
3. `validate_plugin`：`{"dir":"./my-notify"}` 校验 plugin.json 与 Manifest 规则，返回 `{valid, errors[], warnings[]}`。
4. `test_plugin`：`{"dir":"./my-notify"}` 运行 `tests/scenarios.json` 自检场景，返回逐项 PASS/FAIL 报告。
5. `package_plugin`：`{"dir":"./my-notify","out":"./dist"}` 生成确定性 ZIP、`<id>-<version>.manifest.json` 与 checksum；省略 `out` 时输出到 `<dir>/dist`。
6. `keygen`：`{"out_prefix":"./release"}` 生成 Ed25519 密钥对（`release.key` / `release.pub`）；省略 `out_prefix` 时默认前缀 `niceshoply-plugin`。
7. `sign_artifact`：`{"artifact":"./dist/<id>-<version>.zip","key":"./release.key"}` 用 Ed25519 PKCS#8 私钥生成分离式签名 `.sig`。
8. `verify_artifact`：`{"artifact":"./dist/<id>-<version>.zip","pub":"./release.pub"}` 校验 checksum 与 Ed25519 签名（PKIX 公钥）。
9. `publish_artifact`：`{"artifact":"./dist/<id>-<version>.zip","registry":"./registry"}` 发布到本地目录型 Registry（不联网）。

## 3. 工具一览

| 工具 | 只读 | 参数 | 说明 |
|---|---|---|---|
| `list_templates` | 是 | 无 | 列出可用扩展模板 |
| `create_plugin` | 否 | `template`（必填，枚举）、`target_dir`（必填）、`id`、`name`、`vendor` | 生成扩展脚手架；目标目录必须为空或不存在 |
| `validate_plugin` | 是 | `dir`（必填） | 校验 Manifest，成功返回 `{valid, errors[], warnings[]}` |
| `test_plugin` | 是 | `dir`（必填） | 运行自检场景，返回逐项 PASS/FAIL |
| `package_plugin` | 否 | `dir`（必填）、`out` | 生成 ZIP + manifest.json + checksum |
| `sign_artifact` | 否 | `artifact`（必填）、`key`（必填） | 生成分离式 `.sig` 签名文件 |
| `verify_artifact` | 是 | `artifact`（必填）、`pub`（必填） | 校验 checksum 与 Ed25519 签名 |
| `publish_artifact` | 否 | `artifact`（必填）、`registry`（必填） | 发布到本地目录型 Registry |
| `keygen` | 否 | `out_prefix`（默认 `niceshoply-plugin`） | 生成 Ed25519 密钥对 |

本地 stdio 工具在开发者工作区内操作，**不要求** `confirm` 参数；参数严格解码，未知字段、类型错误或缺少必填字段返回 `-32602`。私有密钥不得提交到版本库。

## 4. 资源

- `plugin-kit://spec/manifest-schema`（`application/schema+json`）：Plugin Manifest v1 JSON Schema 原文（`internal/manifest/schema/plugin.schema.json`）。
- `plugin-kit://docs/usage`（`text/markdown`）：本文档。

## 5. 示例

```json
{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","clientInfo":{"name":"agent","version":"1.0"}}}
{"jsonrpc":"2.0","method":"notifications/initialized"}
{"jsonrpc":"2.0","id":2,"method":"tools/list"}
{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"list_templates","arguments":{}}}
{"jsonrpc":"2.0","id":4,"method":"resources/read","params":{"uri":"plugin-kit://spec/manifest-schema"}}
```

## 6. 限制

- `publish_artifact` 只写本地目录型 Registry，不访问 Market 或网络。
- `dev --tunnel` 未实现（REQ-PKIT-009），不属于 MCP 工具。
- 票据/签名只证明本地制品完整性，不等同于市场上架审核。
