# 全局实施基线

先修改需求与接口文档，再生成前端客户端，最后实现代码和测试。跨层依赖、契约不一致、资源串用和缺少变更日志均视为发布阻断问题。

## FE-ARCH-001 实施顺序

1. 固化 Admin/Web 隔离边界、权限矩阵、终端判定、失败路径、测试矩阵和回滚要求。
2. 移除前端根 npm workspace、共享运行时包和集中测试配置；Admin、Web 分别建立依赖、锁文件、工具配置、测试目录和私有 `packages/api-client`。
3. 两个私有客户端分别从唯一 OpenAPI 生成类型并迁移应用调用；禁止保留旧的全局可变客户端兼容层。
4. Admin 完成 Element Plus 按需导入、PC 布局、会话状态机、权限菜单/路由/动作和 ADMIN-001 页面状态。
5. Web 完成单路由注册、PC/Mobile 成对视图宿主、终端隔离目录和本应用共享业务层；本期仅实现首页壳层与异常状态。
6. 分别执行应用级校验，再执行跨应用隔离校验、浏览器矩阵和完整 `task validate`；将实际证据回填到变更日志。

两个应用各自拥有 `package.json`、`package-lock.json`、Vite、TypeScript、ESLint、Vitest、源码、测试、资源、私有 API Client 和构建产物。前端根目录只保留应用入口说明及仓库级治理，不提供 npm workspace、可导入源码或测试工具。测试从 `frontend/tests` 迁入 `frontend/apps/admin/tests` 和 `frontend/apps/web/tests`，测试帮助代码与夹具也不得跨应用共享。

应用构建使用自身 `import.meta.env.BASE_URL` 和 `VITE_API_BASE_URL`；部署环境分别提供 SPA history fallback。Admin 和 Web 的依赖解析、生成检查和构建必须能在干净环境中独立完成，不能依赖遗留的 `frontend/node_modules`。

所有新增非空目录均维护 `README.md`，说明职责、允许内容、禁止事项和维护方式。业务模块 README 还须声明权限要求，Web 模块 README 须声明 PC/Mobile 同步交付要求。

## 服务端边界

FE-ARCH-001 不修改服务端生产实现。HTTP 服务继续固定采用 `cmd → internal/server → api/router → api/v1 → biz → repository → data/pkg`；Admin 前端继续消费 ADMIN-001 现有契约。MySQL、RabbitMQ、审计、事务和 Worker 行为保持既有基线。


## ARCH-REF-001 渐进式结构优化

按事务聚合/映射、消息管线、Admin 路由与页面状态、私有客户端、Web 视图加载、门禁与验证推进。Provider 构造函数不对外暴露；Operate 只能在 WithTransactionProviders 回调内访问集合。Worker 服务装配保留在 internal/worker，消费逻辑归属本服务 consumer 包，集中黑盒测试不导入 internal。纯转换测试将原始 mapping.go/errors.go 与集中夹具复制到临时目录编译，不在业务目录放测试文件。低风险结构拆分直接使用既有回归测试，无需另建 Demo。各阶段以同一变更集同步文档和测试；当前目录无 .git，不能创建提交，恢复版本管理后按阶段提交。回滚恢复应用代码即可，无数据库回滚。
