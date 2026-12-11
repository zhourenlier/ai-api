# 后端测试与校验

每个业务域至少覆盖正常路径、参数非法、未认证/无权限、资源不存在、冲突、幂等和依赖失败。异步能力还须覆盖直接发布确认失败日志、重复消息幂等、重试、DLQ 和 Worker 优雅停止。

数据库事务提交后发布失败不回滚业务数据；相应测试必须断言客户端业务结果不被伪造为失败、结构化日志和指标包含消息上下文。外部依赖集成测试只在 `RUN_INTEGRATION=1` 且 MySQL、RabbitMQ、测试管理服务地址和凭据明确时执行，否则安全跳过；禁止指向生产。

执行 `go vet ./...`、`go test ./...`、Wire/Ent 生成一致性、Provider 边界、集中测试结构、业务函数中文注释和 OpenAPI 校验。新增 Go 导入图门禁阻止 API/Biz 引用 Ent/Data、common/pkg 反向依赖业务层，并以 AST 检查指定 Operate 方法调用 `WithTransactionProviders` 并验证底层 `WithTx` 绑定；路由契约门禁比较路径、方法、鉴权、权限码与响应 Schema；密钥扫描拦截高置信凭据。后端测试仅存于 `server/tests/{unit,contract,integration,validation,fixtures}`。

管理员域覆盖密码与登录成功/失败、会话吊销、RBAC 权限并集、权限拒绝、root 保护、逻辑删除、日志脱敏、分页过滤和日志清理；数据库相关测试仅在外部 MySQL 依赖完整时执行。

集中单元测试以 API v1 窄接口 fake 覆盖请求、错误映射、envelope 与敏感字段隔离，以 fake 消息 transport 覆盖 confirm 失败和重试元数据。外部黑盒测试覆盖管理员主链路；RabbitMQ 测试覆盖确认发布、元数据、reject 和 DLQ 绑定。事务回滚、审计降级及 Worker 重试/重复/停止需在可控制故障的外部环境继续执行。


## ARCH-REF-001 渐进式结构优化

tests/unit/transaction_test.go 用 database/sql 测试替身检查同一事务连接内的查询与写入以及提交/回滚/提交失败，不引入其他关系数据库。worker_test.go 经真实 Consumer.Run 覆盖成功、重复、非法/未知事件、幂等读写失败、永久错误、重试上限、确认失败和关闭。repository_mapping_test.go 将原始纯映射源码和 tests/fixtures 下的夹具放入临时目录运行 Go 测试，集中维护用例且不导入服务 internal。
