# 外部依赖集成测试

仅在 `RUN_INTEGRATION=1` 时执行。运行前必须明确提供外部 PostgreSQL 与 RabbitMQ 地址，然后执行 `task integration:test`；禁止指向生产环境。

管理员黑盒测试还需要 `ADMIN_BASE_URL`、`ADMIN_USERNAME` 和 `ADMIN_PASSWORD`，目标服务必须使用测试数据库。测试覆盖登录、会话吊销、RBAC 并集、root 保护、冲突、审计查询和逻辑删除；RabbitMQ 测试覆盖 publisher confirm、消息元数据和 DLQ 路由。

会员积分全场景真实 PostgreSQL 集成测试（[member_points_test.go](./member_points_test.go)）只需提供已迁移产品子库连接串 `PRODUCT_DATABASE_DSN`（缺省回退 `DATABASE_DSN`），即可单独运行全量 11 组账本/年度分区/并发防超扣/反套利冲抵用例：`RUN_INTEGRATION=1 PRODUCT_DATABASE_DSN="postgres://..." go -C server test -tags=integration -race -v -run TestMemberPointsLedgerIntegrationSuite ./tests/integration/...`。

允许放置：依赖连通性和端到端集成测试。禁止放置：本地基础设施编排、密钥和生产地址。维护时同步更新测试文档和 `docs/CHANGELOG.md`。
