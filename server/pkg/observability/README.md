# 可观测性基础设施（`server/pkg/observability`）

本包提供跨全部 4 个后端服务（`api`、`admin`、`common`、`worker`）复用的零耦合可观测性基础设施：

- **`metrics.go`**：基于 `github.com/prometheus/client_golang` 的独立 Registry 指标引擎，自动暴露 Go/Process 采集器、45 项业务 Counter、Outbox 积压 Gauge、HTTP 黄金指标（`http_requests_total`、`http_request_duration_seconds`、`http_requests_in_flight`）及标准 `sql.DBStats` 连接池指标，同时 100% 向下兼容 `Increment`/`Add`/`Snapshot`。
- **`metrics_server.go`**：与公网业务端口物理隔离的独立内网 `/metrics` HTTP 服务器，默认仅绑定 `127.0.0.1` 并强制执行 IP/CIDR 白名单校验，支持优雅关闭。
- **`trace.go`**：纯 Go 标准库 W3C `traceparent`（`00-<trace_id>-<span_id>-01`）生成、严格解析与上下文注入（使用包私有键类型），实现 HTTP → RabbitMQ → Worker 全链路 `trace_id` 贯通。
