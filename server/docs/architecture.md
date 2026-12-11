# 后端架构

## 分层与组合根

HTTP 服务依赖只能由 `cmd → internal/server → api/router → api/v1 → internal/biz → internal/repository → data/pkg` 向下流动；`pkg` 仅提供基础设施能力，不依赖业务服务。api 与 admin 使用 Google Wire 生成组合根，Worker 使用普通应用工厂。

`internal/server` 仅创建 Gin engine、挂载中间件并调用路由注册；`api/router.go` 仅组织路径、路由组及中间件；`api/v1` 仅负责请求绑定、上下文读取与响应转换。`biz` 按模块定义 `XxxUsecase`，`repository` 按模块定义 `XxxRepository`，每层的 `provider.go` 仅聚合 Wire ProviderSet。禁止保留单体 Handler、Service、万能 Repository 或 `internal/service`。

admin 各层只通过 `services/admin/model` 交换领域数据和领域错误。API v1 依赖窄 Usecase 接口并持有显式请求/响应 DTO；Biz 不导入 Gin、HTTP、Ent、Data 或具体 Repository；Repository 对外隐藏 Ent 并统一完成实体映射与持久化错误分类。

管理端认证与权限必须分为两个 Gin 中间件：`Authenticate` 只解析 Bearer JWT、验证会话并将 Principal 写入上下文；`Authorize(permission)` 只读取该 Principal 并验证 `x-permission` 对应权限。登录匿名，登出和个人信息仅需认证，资源接口按权限码额外授权。

`services/common` 是 HTTP 进程共享服务能力的唯一归属，提供 Health、请求追踪、访问日志、CORS 和无业务语义的 HTTP 审计挂钩，并通过 `common.ProviderSet` 注入。它不得依赖 api/admin/worker、数据层或 Ent，也不得注册业务路由；服务级 Gin engine、鉴权中间件和路由装配仍归属各自 `internal/server`。

业务层函数必须使用紧邻声明的中文职责注释。认证、授权、事务、审计、日志保留和错误映射方法还必须标出其关键边界；`server/tests/validation/check-business-comments.go` 使用 Go AST 检查该规则，范围和排除项以 OPS 开发规则为准。

`data/default` 采用表级 Provider：每张 Ent 表在同名文件中独占全部查询和写入；跨表核心操作仅由 `data/default/operate` 中的 Provider 组合表 Provider 完成。配置以参考项目的 `conf.Configs`、`conf.NewConfig` 和 `conf.ProviderConfSet` 为唯一入口，实际配置必须经 `-config` 或 `CONFIG_FILE` 显式提供。

## 运行进程

- `services/api/cmd/server`：用户 HTTP API，默认 `:8000`。
- `services/admin/cmd/server`：管理 HTTP API，默认 `:8001`。
- `services/worker/cmd/worker`：纯 RabbitMQ 消费进程。
- `cmd/migrate`：显式 MySQL Ent 迁移；服务启动不迁移数据库。

## MySQL 与消息

MySQL 8.0 是唯一关系数据库，MySQL 与 RabbitMQ 由外部运维环境提供；当前运行进程不使用 Redis。跨表组写入、root 初始化和双日志清理只经 `Data.WithTx`。RabbitMQ 使用 `project.events` topic exchange、带前缀的 worker/retry/dead 持久队列和死信交换机，发布及重试使用 deferred publisher confirm，消费者使用 QoS 和 `consumer + message_id` 幂等。

Worker 通过事件类型精确匹配 Handler。非法、未知和永久失败直接 reject 至 DLQ；可重试失败在确认重试消息已被 broker 接收后 ACK 原消息；只有 Handler 成功后才写幂等记录并 ACK。Handler 必须使用 `message_id` 保证自身副作用幂等，以覆盖“副作用成功但幂等写入失败”的重放窗口。

业务在数据库事务成功提交后直接发布 RabbitMQ 事件。发布失败必须记录事件上下文和指标，且不得回滚已经提交的业务事务或伪造客户端失败。此方案不保证数据库与消息原子性，失败可能产生缺失事件；需要可靠投递时，必须通过 ADR 恢复 Outbox 或采用其他可靠投递方案。


## ARCH-REF-001 渐进式结构优化

Data.WithTransactionProviders 通过 WithTx 为每次操作构造同一事务绑定的 Admin/Group/Permission/OperationLog/LoginLog Provider 集合，Operate 不得使用事务外 Data。Repository 的 Ent 转换与分页集中到 mapping.go，错误分类集中到 errors.go。messaging 按 event、client、headers、transport、provider 分责。Worker 的 internal/worker 仅装配资源与生命周期；本服务 consumer 包包含 Consumer（循环、日志、指标）、EventProcessor（校验、分发、成功后幂等）和 DeliveryController（成功 ACK、关闭重排、确认重试、DLQ）。消费管线禁止依赖 Ent、Data、HTTP 或其他业务服务，持久化经窄接口注入。
