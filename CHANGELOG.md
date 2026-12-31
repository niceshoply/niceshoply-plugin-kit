# Changelog — niceshoply-plugin-kit

## [Unreleased]
- 实现 v0.1.0 Go CLI：`create/validate/test/package/keygen/sign/verify/publish/dev` 与 `--help/--version`。
- 新增基于 Plugin Manifest v1 JSON Schema 的语义校验、五个官方模板及声明式自检场景。
- 新增确定性 ZIP、SHA-256 文件清单、Ed25519 签名验签和本地目录 Registry。
- 新增 Remote Go/Node、Sidecar Go SDK 与 WASM Rust ABI 探针；Remote TS 提供 Admin Slot session token helper。
- 新增 loopback Mock 宿主，覆盖 OAuth 安装记录、生命周期、签名 Webhook 投递和权限/重放场景。
- 新增 UC-PLUGINKIT-001～007、traceability 与功能规格；`dev --tunnel` 和网络发布明确列为未实现。
- 许可证状态记为闭源（Proprietary；P-001，2026-12-31）。
- 初始骨架（M2（TASK-M2-03） 启动实现）。
