# 后端与全栈校验脚本

存放后端架构、格式、生成代码、业务函数中文注释、上下文常量/公共封装约定、前端交互约定和交付门禁脚本。当前包含：

- Go 导入图 / Operate 事务检查（`check-import-boundaries.go`）
- Go 代码规模与嵌套深度门禁（`check-code-limits.go`）
- Go 上下文键常量化、Handler 参数/分页公共封装与路由分组审计边界门禁（`check-handler-conventions.go`）
- Go 全仓手写函数中文职责注释门禁（`check-business-comments.go`）
- Gin / OpenAPI 结构化契约与授权信任边界比较（`check-contract.go`）
- 前端代码规模门禁（`check-frontend-limits.mjs`）与前端交互/产品作用域刷新约定门禁（`check-frontend-conventions.mjs`）
- 目录 README、CHANGELOG、流程日志、性能文档、Wire、Ent、PostgreSQL 外部托管架构与高置信密钥扫描

Go 单文件校验器使用 `//go:build ignore` 避免污染 `go test ./...`，由 `Taskfile.yml` 与 `scripts/validate.mjs` 通过 `go run` 执行。脚本不得修改业务源码；新增脚本必须同时接入 `Taskfile.yml` 与 `scripts/validate.mjs` 并同步维护说明。


## ARCH-REF-001 维护说明

导入图检查覆盖 Worker 管线的 Data/Ent/HTTP 禁止依赖，AST 检查 Operate 的 WithTransactionProviders 回调及其 WithTx 工厂绑定。流程日志检查跟随新的 consumer 包。
