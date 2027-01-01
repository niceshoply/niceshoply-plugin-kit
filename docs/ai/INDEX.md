# niceshoply-plugin-kit 上下文索引

> 状态：v0.1.0 已实现；验证命令与边界见功能规格。

| 任务类型 | 必读文件 | 典型允许路径 |
|---|---|---|
| 修改 CLI | `docs/spec/features/plugin-kit.md`、相关 UC、ADR-013、`contracts.lock` | `cmd/`、`internal/cli/`、对应 internal 包与测试 |
| 修改 Manifest 校验 | 共享 `contracts/manifests/plugin.schema.json`、生态规划 §3、UC-PLUGINKIT-002 | `internal/manifest/`；契约快照须与共享源保持一致 |
| 修改 SDK/Mock 宿主 | Webhook/Sidecar/WASM/Extension API 契约、UC-PLUGINKIT-003～005 | `sdk/`、`internal/mockhost/`、`internal/testrunner/` |
| 修改模板/场景 | 五模板功能规格与 UC-PLUGINKIT-001/007 | `templates/`、`fixtures/` |
| 制品与发布 | UC-PLUGINKIT-006、供应链安全规范 | `internal/artifact/`、`internal/cli/` |
| 修改 MCP 服务 | `contracts/mcp/niceshoply-plugin-kit-mcp-v1.yaml`、RFC-2027-012 §4.2.4、UC-PKIT-010、`docs/spec/features/mcp-server.md` | `internal/mcp/`、`internal/cli/cli.go`、`internal/buildinfo/` |
| 修改契约 | 共享契约走 RFC；禁止在产品仓库直接变更权威契约 | 本仓库仅同步只读快照 |

## 验证

- Go：`../.agents/verify-go.ps1 -Repo niceshoply-plugin-kit`（gofmt/build/vet/test）。
- Remote TS：在 `sdk/remote-ts` 执行 `node --test`，或把两个 `*.test.js` 文件显式传给 `node --test`。
- UC 映射：本仓库 UC 卡与 `docs/spec/traceability.yaml` 逐项一致；全局 spec-gate 由 lead 统一执行。
