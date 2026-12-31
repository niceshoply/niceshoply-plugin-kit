# niceshoply-plugin-kit/AGENTS.md

- 系统：`niceshoply-plugin-kit` — 插件开发工具链（Go CLI + Remote/Sidecar SDK + 模板）
- 状态：v0.1.0 已实现（M2 / TASK-M2-03；限制见 `docs/spec/features/plugin-kit.md`）
- 必读：`../niceshoply-shared/docs/03-AI开发规格包/01-AI开发总规范.md`、`../niceshoply-shared/docs/03-AI开发规格包/02-仓库地图与上下文索引.md`、`../niceshoply-shared/docs/04-实施与验收/01-阶段任务清单.md`、ADR-013/014（如适用）
- 边界：不跨产品导入源码；只通过共享仓库 `contracts/` 与生成的 SDK/契约交互；不访问其它系统的数据库
- 禁止：在其他仓库目录内写本产品代码、修改 `../niceshoply-shared/contracts` 未走 RFC、伪造测试
