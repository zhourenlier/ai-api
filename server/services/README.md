# 后端常驻服务 (`server/services`)

每个子目录均是可独立构建、监听端口和部署的常驻进程服务（`admin`、`:8001`；`api`、`:8000`；`common`、`:8002`；`worker`），共享 `pkg/`（含 `pkg/httpmw` 中间件库与 `pkg/paygateway` 支付策略层）、`data/` 与 API 契约；服务之间严禁导入对方的 `internal/` 包。
