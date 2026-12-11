# 开发计划

实现顺序：确认需求和权限 → 更新 OpenAPI → 设计 Ent schema/表级 Provider 与 Operate Provider → 实现模块 Biz Usecase → 实现 `api/v1` Server 与 `api/router.go` → 在事务提交后直接发布 RabbitMQ 事件 → 增加集中黑盒测试 → 更新流程日志、性能分析和 `docs/CHANGELOG.md`。HTTP 进程从 `services/common.ProviderSet` 注入共享能力，api/admin 与管理员受控命令均由 Wire 生成；Worker 由普通工厂装配。管理员域额外以 `services/admin/cmd/bootstrap` 初始化 root，并由 `services/admin/cmd/purge-logs` 在外部受控调度器中执行日志保留清理。

测试、夹具和校验脚本只能位于 `server/tests`；业务目录不得保留测试文件，也不得由测试导入 `services/*/internal`。

PLATFORM-004 执行状态：领域模型与分层解耦、事务/错误/审计、旧基础设施清理、Worker 可靠性、OpenAPI/client、集中测试及门禁均已实现；外部 MySQL/RabbitMQ 实测待受控测试环境提供后执行。未修改 Ent Schema，不产生迁移。


## ARCH-REF-001 渐进式结构优化

先完成已批准的内部结构拆分，再增加集中测试与 AST 边界验证。禁止在生产目录添加测试、暴露测试专用 API 或手改 Ent/Wire 生成文件。内部构造器签名变更不涉及现有 HTTP Wire 装配。
