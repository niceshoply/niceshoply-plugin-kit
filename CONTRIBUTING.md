# 参与贡献 niceshoply-plugin-kit（CONTRIBUTING，内部）

> **仓库性质：闭源（Proprietary，保留所有权利，当前不对外公开；P-001，2026-12-31）。** 本仓库仅限项目内部人员与授权协作者参与；不得对外分发代码、文档或制品。外部/第三方协作者参与前须由项目负责人确认并签署内部 CLA/贡献者协议（见 §4）。

`niceshoply-plugin-kit` 是 NiceShoply 插件开发工具链 v0.1.0：Go CLI（`create/validate/test/package/keygen/sign/verify/publish/dev`）、Remote Go/Node SDK、Sidecar Go SDK、WASM Rust 探针、五个扩展模板和本地 Mock 宿主；遵循 Plugin Manifest v1 与 ADR-013。

## 1. 必读顺序（AI 开发规格包）

1. `../niceshoply-shared/AGENTS.md`（全局入口）
2. `../niceshoply-shared/docs/README.md`
3. `../niceshoply-shared/docs/03-AI开发规格包/01-AI开发总规范.md`
4. `../niceshoply-shared/docs/03-AI开发规格包/02-仓库地图与上下文索引.md`
5. 任务卡指定的 UC 规格卡、功能规格、领域规则、ADR（尤其 ADR-013 扩展三层模型）、相关 `../niceshoply-shared/contracts/` Schema
6. 本仓库 `AGENTS.md`、`docs/spec/features/plugin-kit.md`、`docs/ai/INDEX.md`、`contracts.lock`

补充：`03-任务卡与执行流程.md`、`04-质量门禁与完成定义.md`、`05-禁止事项与架构约束.md`、`06-跨仓库变更流程.md`、`07-可执行规格与契约测试规范.md`、`08-架构约束与自动检查规则.md`。

## 2. 任务卡与开发流程

- 只按任务卡（`TASK-*`）范围修改；发现规格冲突/契约缺失/权限边界不清时停止并报告，不猜测。
- 契约唯一源在 `../niceshoply-shared/contracts/`，禁止在本仓库私改契约或手改生成物；跨系统/契约变更走 RFC + ADR（`../niceshoply-shared/docs/03-AI开发规格包/06-跨仓库变更流程.md`）。
- 按任务卡要求更新 `docs/spec/traceability.yaml`、证据与 `CHANGELOG.md`；不得伪造测试或写未验证的“已通过”。
- 新增/修改行为需有测试；不得删除/削弱既有断言；不修改既有测试来让实现“变绿”。
- 私钥、签名密钥、测试产生的临时密钥不得提交到仓库（`keygen`/`sign` 的产物只留在本地/临时目录）。

## 3. 本地构建、测试与门禁

要求 Go 1.26（见 `go.mod`）；Node >= 20（Remote TS SDK 测试）。

```bash
# Go 格式 / 静态检查 / 构建 / 测试
gofmt -l .                       # 必须无输出
go vet ./...
go build ./cmd/niceshoply-plugin-kit
go test ./...

# Remote TS SDK 测试
node --test "sdk/remote-ts/webhook.test.js" "sdk/remote-ts/slot.test.js"
```

- 说明：`README.md` 中的 `& "..\.agents\verify-go.ps1" -Repo niceshoply-plugin-kit` 为工作区本地辅助脚本（在 Docker `golang:1.26-bookworm` 中执行 `gofmt`/`go build ./...`/`go vet ./...`/`go test ./...`），CI 或本地可直接运行上述等价命令。
- Rust/WASM 探针（`sdk/wasm-rust`）当前不在常规验证范围（见 `README.md`）；涉及 `wasm` 变更时需在 PR 中明确说明验证方式与未验证范围。
- 依赖漏洞/密钥扫描按共享仓库基线执行：`bash ../niceshoply-shared/tools/security-scan.sh`（在共享仓库内运行 `make security`），CI/发布前补跑 `govulncheck`、`trivy`、`gitleaks`。

## 4. DCO 与内部 CLA

- **DCO**：所有提交必须带 `Signed-off-by: Real Name <email>`（`git commit -s`），确认符合 [Developer Certificate of Origin 1.1](https://developercertificate.org/)。
- **内部 CLA/版权归属**：内部贡献版权归项目权利人，按 Proprietary 内部许可管理；外部/承包/协作者须先由项目负责人确认并签署内部 CLA/贡献者协议（占位：联系人与协议文本由负责人补充）。
- **来源合规**：禁止复制来源不明或许可证不兼容的代码/素材；禁止将本仓库代码复制到 Apache-2.0 仓库（`niceshoply`、`niceshoply-app`），除非版权人同意并调整许可。

## 5. PR、评审与门禁

1. 从 `main` 创建小型、聚焦的分支；禁止直接推送受保护的 `main`。
2. 填写 [`.github/PULL_REQUEST_TEMPLATE.md`](.github/PULL_REQUEST_TEMPLATE.md)：变更摘要、关联任务卡/需求 ID/UC/ADR/RFC、**测试证据**（实际命令与输出或 CI 链接，未运行说明原因）、兼容影响。
3. 门禁与 CI 必须通过；Critical/High 安全问题阻断合并。
4. 至少一名评审者批准；制品格式/签名/安全/契约相关变更需两名评审者批准。
5. 提交信息建议 Conventional Commits 风格（`feat(cli): ...`、`fix(sdk): ...`、`docs: ...` 等）；合并保留 DCO `Signed-off-by`。

## 6. 代码风格与硬约束

- **Go**：`gofmt`、`go vet`、`go test ./...` 通过；CLI 命令行为遵循 `docs/spec/features/plugin-kit.md` 与 UC 规格卡。
- **TypeScript/JS SDK**：保持现有无构建依赖的纯 ESM 风格与 `node --test` 测试通过；`sdk/remote-ts/package.json` 为 `private: true` + `UNLICENSED`，不发布公共 npm。
- **安全约束**：制品签名使用 Ed25519，私钥不得提交/写入日志；Mock 宿主默认仅监听 loopback，`dev --tunnel` 明确返回未实现；`publish` 只操作本地目录，不做网络发布；校验规则不得为通过测试而放宽。
- **边界**：不跨产品导入源码；不访问其它系统数据库；遵循 ADR-013（remote/sidecar/wasm 三层模型与扩展数据 API 边界）。
- **禁止提交**：密钥、Token、私钥、真实个人数据、未脱敏日志、构建缓存/产物。

## 7. 许可证与版权声明

- 本仓库当前**闭源（Proprietary，保留所有权利）**，不提供开源许可证；`sdk/remote-ts/package.json` 标记 `private: true` + `UNLICENSED`，不发布到公共 registry。
- 未经项目负责人书面授权，不得对外复制、分发、再许可本仓库代码、模板或文档。
- 第三方依赖须与当前使用方式兼容，新增依赖须经评审并更新 `go.mod` / `go.sum`。

## 8. 安全披露

请勿在公开渠道提交安全漏洞；内部报告渠道与响应流程见 [SECURITY.md](SECURITY.md)。
