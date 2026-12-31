# 可观测性与企业微信主动告警规格（OBSERVABILITY-001）

## 1. 目标与架构总览

本模块为 `api`、`admin`、`common`、`worker` 全部 4 个后端进程提供统一的生产级可观测性与主动运维告警能力，零数据库表变更、零 OpenAPI 破坏性变更：

1. **Prometheus 标准指标与独立内网 `/metrics` 端点**：
   - `server/pkg/observability` 迁移至 `github.com/prometheus/client_golang`（独立 Registry，不污染全局注册表），100% 向下兼容既有 `Increment` / `Add` / `Snapshot` 接口。
   - 覆盖 Go/Process 运行时指标、主库 `go_sql_*` 连接池指标、45 项业务 Counter、Outbox 积压/死信 Gauge 以及 HTTP 黄金指标（`http_requests_total`、`http_request_duration_seconds`、`http_requests_in_flight`）。
   - 四服务独立内网监听（默认 `127.0.0.1:9000~9003`，与业务公网端口物理隔离）并强制校验 IP/CIDR 白名单（未配置白名单时仅放行回环地址 `127.0.0.1`/`::1`）。
2. **W3C `traceparent` 全链路贯通（HTTP → MQ → Worker）**：
   - 纯 Go 标准库实现 W3C Trace Context（`00-<32hex trace_id>-<16hex span_id>-01`），入口 HTTP 中间件解析或生成 `traceparent`、回写响应头、在结构化 JSON 日志关联 `trace_id`；
   - `pkg/messaging` 发布及 Outbox 兜底时自动写入 AMQP `Headers["traceparent"]`；Worker 消费端自动提取并注入 `ctx` 及消费日志 `trace_id`。
   - 预留 `observability.tracing.otlp_endpoint` 配置位，便于后续按需接入外部 APM。
3. **企业微信群机器人告警（`server/pkg/alert/`）与 Worker 巡检**：
   - 纯标准库 `WeComSender` 发送 Markdown 告警卡片（生产环境强校验 `https://qyapi.weixin.qq.com`、禁 30x 重定向、URL `key` 自动脱敏）；未配置时自动降级为 `LogSender`。
   - `redisx.AlertDeduplicator` 以 Redis 5.x 兼容 `SET NX EX` 按告警键执行静默窗口防风暴（默认 15m），Redis 异常自动降级进程内有界去重表（上限 1024）。
   - Worker 内置 `alertInspector` 周期巡检 Outbox 死信/积压、短信网关连续失败与 MQ DLQ 增长，支持 `-run-once=inspect:alerts` 单次触发。
4. **Prometheus 告警规则模板**：
   - 提供 [alerts.yml](file:///e:/wwwroot/zhourenlier/new/server/deploy/monitoring/alerts.yml) 8 条标准规则供外部 Prometheus 直接导入。

---

## 2. 独立指标端口规划

| 服务 | 业务端口 | 独立内网指标地址（默认） | 保护策略 |
| :--- | :---: | :---: | :--- |
| `api` | `:8000` | `127.0.0.1:9000/metrics` | 仅内网绑定 + IP/CIDR 白名单 |
| `admin` | `:8001` | `127.0.0.1:9001/metrics` | 仅内网绑定 + IP/CIDR 白名单 |
| `common` | `:8002` | `127.0.0.1:9002/metrics` | 仅内网绑定 + IP/CIDR 白名单 |
| `worker` | 无 | `127.0.0.1:9003/metrics` | 仅内网绑定 + IP/CIDR 白名单 |

---

## 3. 安全与回滚策略

- 企业微信机器人 `webhook_url` 仅允许配置在本地私有 `server/deploy/configs/config.yaml`（已被 `.gitignore` 忽略），严禁提交 Git。
- 任意模块均可通过配置一键关闭（`observability.metrics.enabled: false`、`observability.tracing.enabled: false`、`observability.alert.enabled: false` 或 `alert.provider: log`），无数据库回滚风险。
