# 全局测试基线

统一发布入口为 `task validate`。后端测试仍集中在 `server/tests`；FE-ARCH-001 将前端测试、配置和夹具分别迁入 Admin 与 Web 应用，禁止根级共享前端测试帮助代码。

## FE-ARCH-001 门禁

- 隔离：两个应用分别拥有锁文件和私有同名 `@project/api-client`；禁止跨应用导入、前端根共享运行时代码、错误的同名包解析及 Web 引入 Element Plus。
- 契约：两份生成类型均与唯一 OpenAPI 一致；Admin 覆盖 Bearer、`data.items`、分页、请求 ID 和 401/403/5xx/网络/取消/非 JSON，Web 覆盖用户健康接口及相同基础错误语义。
- 静态质量：两个应用分别执行格式检查、零警告 Lint、严格类型检查、单元/组件测试和生产构建；所有手写 TypeScript 均进入 ESLint，生成文件仅按明确路径排除。
- Admin：覆盖登录成功/失败和重复提交、会话恢复、失效 Token、恢复网络失败与重试、退出、目标路由、权限菜单/路由/动作、辅助权限缺失、root 保护、403/404，以及列表和 CRUD/日志的加载、空态、成功和各类失败。
- Web：覆盖 767/768 断点、1440 桌面、375 手机、820 平板、移动 UA 宽屏、宽屏触控 PC、窗口缩放和旋转；验证每条路由 PC/Mobile 成对、无跨端展示依赖且切换后 URL 与共享状态不丢失。
- 浏览器：Admin 在 1366x768 验收，并验证小于 1024px 的不支持状态；Web 在 1440x900、375x812、820x1180 验收。页面不得重叠、截断或出现异常横向滚动，控制台和页面错误为零。
- 仓库：目录 README、文档、流程日志说明、性能记录、CHANGELOG、密钥和构建产物约束均通过；最终执行完整 `task validate`。

ADMIN-001 后端仍验证认证、RBAC 并集、root 保护、冲突、管理员 CRUD、会话吊销、逻辑删除、审计与登录日志。RabbitMQ 仍验证 confirm、元数据、重试、幂等和 DLQ；外部集成测试仅在 `RUN_INTEGRATION=1` 且 MySQL、RabbitMQ 和测试管理服务配置完整时运行。


## ARCH-REF-001 渐进式结构优化

执行 task validate（当前工作站使用 go run github.com/go-task/task/v3/cmd/task@v3.44.1 validate）。新增事务提交/回滚/提交错误与五类 Provider 绑定、Repository 映射/错误分类、Worker 确认时序矩阵、Admin 清单与权限一致性、页面状态异常路径以及 Web 视图加载竞态/失败测试。外部 MySQL/RabbitMQ 仅在显式 RUN_INTEGRATION=1 和配置完整时实测，跳过不能视为外部链路通过。
