# niceshoply-plugin-kit 补充禁止事项（docs/ai/do-not.md）

以下事项在本产品内**绝对禁止**（与共享仓库 `docs/03-AI开发规格包/05-禁止事项与架构约束.md` 同等效力）：

1. 跨产品仓库导入源码或 Go module；产品间只通过共享仓库 `contracts/` 与生成 SDK/发布物交互。
2. 其他系统不得直接访问本系统数据库；本系统也不直接访问其他系统数据库。
3. 写接口无幂等键/业务唯一约束；对外接口返回 `tenant_id`；业务数据缺少租户隔离设计（ADR-012）。
4. 用浮点存金额、混币种相加、本地时区时间入库、对外暴露自增 ID。
5. 手改 `contracts/` 生成的代码或未走 RFC 修改 `contracts/`。
6. 修改/删除测试断言、保留未登记的 `known_failure`、只覆盖 happy path。
