# 技术债台账（niceshoply-plugin-kit）

> 字段：ID、描述、引入任务、原因、影响、风险等级、负责人、清理触发条件、目标版本。
> `known_failure` 的 UC 与 parity 夹具必须登记在此。

## 1. known_failure 清单（main 分支允许，发布 tag 不允许）

| ID | 说明 | 引入任务 | 登记日期 |
|---|---|---|---|
| （当前无） | | | |

## 2. 技术债

| ID | 描述 | 引入任务 | 原因 | 影响 | 风险 | 负责人 | 清理触发条件 | 目标版本 |
|---|---|---|---|---|---|---|---|---|
| DEBT-PKIT-001 | `dev --tunnel` 未实现 | TASK-M2-03 | v0.1 无外部隧道服务且禁止联网发布 | 公网 OAuth/Webhook 联调需人工配置 | 低 | Plugin Kit | 隧道服务与凭据方案确定 | v0.2 |
| DEBT-PKIT-002 | WASM 仅源码探针，未做 Rust 编译/wazero 运行验收 | TASK-M2-03 | 当前 Go/Windows 验证环境不含 Rust/WASM 宿主 | 不能据此承诺生产沙箱安全 | 中 | Plugin Kit + Runtime | CI 增加 Rust target 与 wazero 探针环境 | v0.2 |
| DEBT-PKIT-003 | publish 仅本地 Registry，无 Market 审核/网络发布 | TASK-M2-03 | 任务边界明确禁止外部服务 | 不能替代生产分发链路 | 低 | Plugin Kit + Market | Market API 与认证契约稳定 | v0.2 |
