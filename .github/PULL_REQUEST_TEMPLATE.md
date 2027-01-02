## 变更摘要

<!-- 说明做了什么、为什么 -->

## 关联

- 任务卡 / 需求 ID / UC：TASK- / REQ-PKIT- / UC-PLUGINKIT-
- ADR / RFC：<!-- 跨系统契约、架构、安全边界变更必须关联；无则填“无” -->

## 变更类型

- [ ] 缺陷修复 `fix`
- [ ] 新功能 `feat`
- [ ] 文档 `docs`
- [ ] 重构 / 测试 / CI
- [ ] 破坏性变更（说明影响与迁移方式）

## 测试证据

<!-- 列出实际运行的命令与结果（如 go test ./...、node --test ...）或 CI 链接；未运行的说明原因。不要只写“已测试”。 -->

```text
# 示例：
# gofmt -l .
# go vet ./...
# go test ./...
# node --test "sdk/remote-ts/webhook.test.js" "sdk/remote-ts/slot.test.js"
```

## 兼容影响

- [ ] 无兼容影响
- [ ] 有兼容影响（说明 CLI/SDK/模板/制品格式、Manifest 契约、兼容矩阵等影响与迁移步骤）

## 检查清单

- [ ] 提交包含 DCO `Signed-off-by`（`git commit -s`，Developer Certificate of Origin 1.1）
- [ ] 我确认本次贡献按 Apache License 2.0 授权（与本仓库 LICENSE 一致），且有权提交所包含的代码/资产
- [ ] 未提交私钥、密钥、Token、真实个人数据或未脱敏日志
- [ ] 新增/修改行为有对应测试，未削弱既有断言；未手改契约/生成物
- [ ] 未公开披露安全细节（安全报告见 `SECURITY.md`）
