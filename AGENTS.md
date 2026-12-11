# AI 开发约束

## 开始前

- 先阅读 `OPS_DEVELOPMENT_RULES.md` 和相关 `server/docs/`、`frontend/docs/` 需求、契约及开发计划。
- OpenAPI `server/third_party/openapi/openapi.yaml` 是唯一 API 契约；前端只能经 `@project/api-client` 调用服务。
- 需求、权限、异常路径或验收标准不明确时，先补文档并取得确认。

## 实现约束

- 后端只允许 `Handler → Biz → Repository → Data/pkg` 单向依赖；`pkg` 不得依赖业务服务。
- 仅可修改 `server/data/default/ent/schema/` 下的 Ent 模型；生成的 `ent/` 代码严禁手改。
- MySQL 8.0 是唯一关系数据库。禁止引入 PostgreSQL、pgx、Docker/Compose 或运行时生产迁移。
- 业务事务提交后才能直接发布 RabbitMQ；发布确认失败必须记录结构化错误和指标，不能回滚已提交事务或向客户端伪造业务失败。
- 不得提交密钥、真实配置、构建产物或依赖目录；不得绕过类型检查、测试、格式化、契约或生成代码校验。
- 新增纳入版本控制的业务、文档或脚本目录时必须包含说明职责、允许内容、禁止事项和维护方式的 `README.md`。

## 核心变更同步

核心变更包括业务能力、接口、数据模型、权限、配置、流程日志及性能关键路径。每次变更必须在同一提交中同步更新契约、前后端文档、测试、流程日志说明、性能分析和 `docs/CHANGELOG.md`。

`docs/CHANGELOG.md` 的每条核心业务更新必须使用 `## [YYYY-MM-DD] 业务域 — 标题`，并包含需求/业务域编号、变更范围、API/数据/权限/消息影响、验证、流程日志与性能影响、风险和回滚。

提交前运行 `task validate`。未执行的检查及原因也必须写入 `docs/CHANGELOG.md`。
