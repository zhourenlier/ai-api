# OPS 开发规则

## 阶段门禁

| 阶段 | 必需产物 | 通过标准 |
| --- | --- | --- |
| 需求确认 | 需求文档 | 目标、边界、角色权限、失败路径和验收标准明确 |
| 架构与接口 | OpenAPI、接口文档、计划 | 版本、鉴权、错误码、分页和依赖方向明确 |
| 实现 | 分层代码、目录 README | 通过 `Handler → Biz → Repository → Data/pkg` 依赖约束 |
| 测试联调 | 测试、流程日志、性能分析 | 代码、契约、成功/拒绝/异常日志和性能门禁通过 |
| Review | 更新日志、风险、回滚、验证证据 | 计划、实现、验证和回滚说明一致 |

## 服务架构与 AI 开发边界

- HTTP 服务依赖只能沿 `cmd → internal/server → api/router → api/v1 → internal/biz → internal/repository → data/pkg` 向下流动；`pkg`、`services/common` 不得依赖业务服务、数据层或 Ent。
- `internal/server` 只创建 Gin engine、挂载中间件并调用路由注册；`api/router.go` 只组织路径、路由组和中间件；`api/v1` 只做 HTTP 转换，三者不得调用数据 Provider 或 Ent。
- 认证与授权必须使用两个独立中间件：认证中间件只验证凭据并写入 Principal；授权中间件只读取 Principal 并校验路由权限码。登录、登出和仅需认证的接口不得复用权限校验中间件。
- `biz` 按业务模块定义 `XxxUsecase`，只依赖本服务 Repository；`repository` 按模块定义 `XxxRepository`，只组合表级 Provider 或 Operate Provider。各层 `provider.go` 只允许聚合 Wire ProviderSet。
- 共享 HTTP 服务能力必须放入 `server/services/common` 并经 ProviderSet 注入；api/admin 禁止保留 `internal/service`、单体 `Handler`、单体 `Service` 或跨模块万能 Repository。
- AI 进行核心重构时必须先确认契约与现有行为；不得通过占位 Usecase、伪造 Repository、手写 Wire 生成文件或绕过架构校验来满足目录规则。无业务用户端仅保留边界 README，新增业务后再按模块创建代码。
- 所有手写业务层函数和方法必须紧邻声明提供中文职责备注；涉及认证、授权、事务、审计、保留期或错误映射时必须说明关键约束。范围为 `data/default`（含 `operate`）以及 api/admin 的路由、v1、biz、repository、server；排除 Ent/Wire 生成代码、cmd、Provider 聚合、pkg 和 common，并由 AST 校验阻断缺失或空泛备注。

## 契约与基础设施

- OpenAPI 是前后端唯一契约来源；所有响应使用统一 `code`、`message`、`data`、`requestId` 结构。
- MySQL 8.0 和 RabbitMQ 由外部运维环境提供；当前运行进程不依赖 Redis。本仓库不包含 Docker、Docker Compose 或环境构建脚本。
- MySQL 迁移仅由 `task migration:run` 显式执行；生产服务启动时禁止迁移。
- RabbitMQ 使用 `project.events` topic exchange、重试队列、死信交换机和持久化 DLQ；消费者按事件类型分发，以 `consumer + message_id` 幂等并只在处理成功后写标记和 ACK。
- 业务事务成功后直接发布消息并等待 publisher confirm。该策略不保证数据库与消息原子性；若需要可靠投递，必须通过 ADR 引入 Outbox 或其他方案。

## 质量、日志与更新记录

- 业务流程日志必须为 JSON，至少包含时间、级别、服务、追踪 ID、业务动作、结果、错误码和耗时；管理端关键写操作另记审计日志。
- 本地 Hook 与 CI 都调用 `task validate`。集成测试仅在 `RUN_INTEGRATION=1` 且外部依赖地址完整时执行，否则安全跳过。
- 每次核心变更必须新增或更新 `docs/CHANGELOG.md` 的带日期条目：`## [YYYY-MM-DD] 业务域 — 标题`，按日期倒序维护，并写明需求编号、范围、影响、验证、流程/性能、风险和回滚。
