# Worker 入口

运行 `go run ./services/worker/cmd/worker` 启动 RabbitMQ Consumer。需要 `WORKER_ENABLED=true`、外部 MySQL 和 RabbitMQ 配置。

允许放置：进程启动、信号处理和关闭超时。禁止放置：业务装配细节和手工基础设施连接。维护时同步更新运行文档和 `docs/CHANGELOG.md`。
