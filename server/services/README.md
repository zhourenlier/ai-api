# API 服务

每个服务独立构建、监听端口和发布，但共享 `pkg/`、`data/`、`common/` 与 API 契约。`common` 仅承载可注入的进程共享 HTTP 能力；服务之间不得导入对方的 `internal/` 包。
