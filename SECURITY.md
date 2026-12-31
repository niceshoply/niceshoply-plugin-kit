# 安全政策（Security Policy）— niceshoply-plugin-kit

> **仓库性质：闭源（Proprietary，保留所有权利，当前不对外公开；P-001，2026-12-31）。** 本仓库不是公开仓库；安全问题仅限内部人员与授权协作者通过私有渠道报告。**禁止在公开渠道或公开 Issue 中披露任何安全细节。**

本文件适用于 `niceshoply-plugin-kit`（NiceShoply 插件开发工具链：Go CLI、Remote Go/Node SDK、Sidecar Go SDK、WASM Rust 探针、扩展模板与本地 Mock 宿主）。

## 支持的版本

| 版本 | 支持状态 |
|---|---|
| `0.1.x`（当前 `0.1.0`） | ✅ 内部支持：接收报告、评估并修复 |
| `< 0.1` / 历史快照 / 非受控分支 | ❌ 不支持 |

## 披露渠道（内部 / 私有）

- **内部安全联系人邮箱**：`security@niceshoply.example`（**占位：发布/启用前需由项目负责人替换为内部安全负责人或值班邮箱**）。
- **内部问题跟踪**：内部任务/问题系统（占位：由项目负责人指定）；仓库仅对受信协作者可见时使用私有 GitHub Security Advisory。
- **禁止**：不得在公开 Issue、Discussion、公开 PR、社交媒体或公共群聊披露漏洞细节、PoC、私钥或签名绕过方法。如误发公开渠道，立即通知安全联系人并按指示处理。

报告中请包含：受影响版本 / commit、受影响组件（CLI / SDK / 模板 / Mock 宿主 / 制品格式）、漏洞类型与影响、最小复现步骤或 PoC、修复建议。

## 响应流程与时限

| 阶段 | 目标时限（工作日，内部尽力而为，非 SLA） |
|---|---|
| 确认收悉 | ≤ 3 |
| 影响评估与严重级别判定（CVSS、受影响版本） | ≤ 7 |
| 修复：Critical | ≤ 7 天（评估后） |
| 修复：High | ≤ 30 天（评估后） |
| 修复：Medium / Low | 下一内部版本或与负责人协商 |
| 公告/通知 | 修复版本发布后更新 CHANGELOG 并通知受影响产品仓库负责人（涉及公开制品时按对应 `SECURITY.md` 协调） |
| 致谢 | 经报告者同意，在内部记录/发布说明中致谢 |

对签名/发布密钥泄漏执行轮换与撤包预案（吊销密钥、重新签名、通知下游、必要时召回制品），原则见 `../niceshoply-shared/docs/02-技术架构/05-安全与开源治理.md` §9.2。

## 范围

### 在范围内

- **制品签名与密钥**：Ed25519 密钥生成（`keygen`）、签名/验签（`sign`/`verify`）绕过、私钥处理不当/泄露、签名可伪造、`.sig` 绑定缺失；
- **制品格式**：`package` 生成的确定性 ZIP 与 SHA-256 文件清单被篡改（路径穿越、符号链接、重复条目、大小上限绕过）、制品完整性校验绕过；
- **Manifest 校验**：`validate`/`test` 对 Plugin Manifest v1 JSON Schema 与语义规则（权限声明、runtime type 等）的校验绕过、权限提升未被拒绝；
- **Mock 宿主与 dev 命令**：`dev`/Mock 宿主仅监听 loopback 的约束被绕过、Webhook 签名校验/重放防护缺陷、OAuth 安装 code 处理缺陷、target 白名单绕过导致 SSRF；
- **本地 Registry / 发布**：`publish` 本地目录写入边界、路径穿越、覆盖任意文件；
- **SDK**：Remote Go/Node、Sidecar Go SDK 的验签（HMAC-SHA256）、slot session token、RPC/scope 校验缺陷；
- **模板与依赖**：官方模板中的不安全默认配置、依赖/供应链与凭据泄露。

### 不在范围内

- 其它产品仓库实现问题（`niceshoply`、`niceshoply-shared`、`niceshoply-theme-kit`、`niceshoply-market`、`niceshoply-network` 等的 `SECURITY.md`）；
- 无实际影响或无 PoC 的自动化扫描输出、拒绝服务类压测/资源耗尽；
- 第三方上游依赖自身的问题（请同时报上游；如影响本项目默认配置仍请内部告知）；
- 文档明确声明的未实现项（如 `dev --tunnel` 明确返回未实现错误、`publish` 仅本地目录不执行网络发布、Rust/WASM 构建不在当前验证范围），除非发现可绕过安全预期的缺陷；
- 本地开发示例密钥/测试夹具（明确仅用于本地或测试）。

## 相关链接

- [参与贡献（CONTRIBUTING.md）](CONTRIBUTING.md)
- 规格与验证：`docs/spec/features/plugin-kit.md`、`README.md`
- 安全与开源治理基线：`../niceshoply-shared/docs/02-技术架构/05-安全与开源治理.md`
- 发布工具与检查清单：`../niceshoply-shared/tools/release/RELEASE_CHECKLIST.md`
