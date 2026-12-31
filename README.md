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
```

模板：`remote-notify`、`remote-payment`、`sidecar-payment`、`admin-slot`、`wasm-fee`。目标目录必须为空。制品签名使用 Ed25519；私钥不得提交。

## Mock 宿主

默认仅监听 loopback：

- `POST /__mock/install`：记录 OAuth 安装 code 并返回回调 URL。
- `POST /__mock/webhook`：发送带契约 HMAC 头的 Mock 事件；target 仅限 loopback。
- `POST /__mock/lifecycle`：模拟启停、升级和卸载。
- `GET /__mock/health`：健康检查。

`dev --tunnel` 明确返回未实现错误（REQ-PKIT-009）。`publish` 仅操作本地目录，不执行网络发布。

## 验证

```powershell
& "..\.agents\verify-go.ps1" -Repo niceshoply-plugin-kit
node --test "sdk/remote-ts/webhook.test.js" "sdk/remote-ts/slot.test.js"
```

Rust/WASM 构建不在当前验证范围。完整规则、制品格式和限制见 `docs/spec/features/plugin-kit.md`。

## 许可证

当前闭源（Proprietary），保留所有权利，暂不提供开源许可证；后续是否开源另行决定。

## 贡献与治理

- 参与贡献：[CONTRIBUTING.md](CONTRIBUTING.md)
- 安全披露：[SECURITY.md](SECURITY.md)（闭源内部仓库，仅限内部私密渠道）
- 许可证：闭源（Proprietary，保留所有权利；见上文「许可证」）
- 发布：发布检查清单与 SBOM/校验和/签名工具位于共享仓库 `niceshoply-shared/tools/release/`（`RELEASE_CHECKLIST.md`、`sbom.sh`、`checksums.sh`）。
