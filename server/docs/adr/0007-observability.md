# ADR 0007：可观测性体系（Prometheus 指标、OpenTelemetry 追踪与企业微信告警）

- 状态：Accepted
- 日期：2026-12-30

## 背景

当前 `server/pkg/observability/metrics.go` 仅维护进程内 `atomic.Uint64` Map 计数器快照，商用上线后面临三类观测盲区：
1. 缺乏标准的 Prometheus `/metrics` 抓取端点，无法观测 HTTP/Worker 耗时分位数（P50/P95/P99）、队列重试/死信深度、Outbox 积压、连接池水位与限流命中率；
2. 请求跨越 `api/admin/common → RabbitMQ / Outbox Relay → worker → ProductDB` 异步链路时，仅凭日志检索 `request_id` 难以定位跨进程慢调用与阻塞环节；
3. Outbox 标记 `dead`、消息进入 `.dead` 死信队列、产品建库失败、财务对账差异或未预期 `500` 故障缺少即时触达运维团队的主动告警手段。

## 决策

1. **Prometheus `/metrics` 标准指标暴露**：
   - 演进 `server/pkg/observability` 接入 `prometheus/client_golang`，保留既有业务计数器语义并注册到独立 `prometheus.Registry`，补充 Go Runtime / Process Collector、HTTP 请求计数与耗时 Histogram、RabbitMQ 消费耗时与重试/DLQ Counter、Outbox `pending`/`dead` Gauge、`ProductDBManager` 连接池水位 Gauge、限流命中与 Redis 降级 Counter；
   - **高基数防呆（Cardinality Guardrail）**：HTTP `route` 标签强制使用 Gin 路由模板 `ctx.FullPath()`（未命中路由统一归为 `"unmatched"`），**严禁**将 `user_id`、`order_no`、`device_code`、手机号或原始动态 URL 作为 Prometheus Label；
   - **暴露边界**：通过配置 `observability.metrics` 支持独立内部管理监听端口（使无业务 HTTP 端口的 `worker` 也可统一暴露 `/metrics` 与探针）或内网 CIDR 白名单保护，严禁在公网业务端口裸奔暴露。
2. **OpenTelemetry（OTel）跨进程分布式追踪**：
   - 集成 OpenTelemetry Go SDK，经 OTLP（HTTP/gRPC）异步批量导出至外部 Collector；默认支持通过 `observability.tracing.enabled` 开关与 `ParentBased(TraceIDRatioBased)` 比例采样，Collector 不可达时静默丢弃并计数，**严禁阻塞业务请求或消费协程**；
   - **全链路上下文传播与日志联动**：HTTP 层提取/注入 W3C `traceparent` 并与 `X-Request-ID` 关联；`pkg/logging`（`slog`）在活跃 Span 下自动附加 `trace_id` 与 `span_id` 字段（完全保留既有结构化流程日志字段）；`pkg/messaging.Publisher` 将追踪上下文注入 AMQP Headers 与 Outbox 元数据，`worker` 消费者与 `Relay` 自动提取恢复父 Span。
3. **企业微信群机器人（WeCom Group Robot）主动告警**：
   - 在 `server/pkg/observability` 实现与业务回调包 `server/pkg/webhook` 物理隔离的异步告警器 `Alerter`：内置有界缓冲队列、后台单/少协程发送与 5 秒 HTTP 超时；
   - **去重与防风暴**：按 `alert_key`（如 `service + code + product_id`）维护时间窗去重与抑制计数合并（支持 Redis 跨实例协同并可降级为本地内存窗口），避免故障期触发企微机器人每分钟 20 条限频；
   - **必报高优事件**：`OUTBOX_WRITE_FAILED`、`OUTBOX_MESSAGE_DEAD`、`MSG_MAX_ATTEMPTS_EXCEEDED`（入 `.dead`）、产品建库失败、HTTP `500`/Panic Recover、短信网关连续失败与财务对账差异；
   - **密钥与载荷脱敏红线**：企微机器人 Webhook 地址（如 `https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=<YOUR_WEBHOOK_KEY>`）仅允许由外部 `config.yaml` 或环境变量注入，严禁写入仓库代码或文档；告警 Markdown 仅包含环境、服务名、`product_id`、`request_id`/`trace_id`、错误码与脱敏摘要，严禁包含手机号、密码、JWT、私钥或支付凭证。

## 备选方案对比

1. **强绑定商业 APM SDK**：引入供应商锁定与额外闭源探针开销，不利于自托管与多云迁移；采用 Prometheus + OTLP 开放标准可对接任意外部监控平台。
2. **仅依赖外部 Prometheus Alertmanager 发告警**：部署初期若外部 Alertmanager 尚未就绪，Outbox dead 与 DLQ 堆积将无告警覆盖；内置轻量企微告警器可在零外部告警中心前提下提供保底触达，并与 `deploy/monitoring/alerts.yml` 规则互补。

## 影响、风险与回滚

- **影响**：后续在序号 5（`OBSERVABILITY-001`）落地配置、指标注册、OTel 初始化与企业微信告警发送器，并随各业务域接入关键告警事件。
- **风险**：若误将高基数字段写入 Prometheus Label 会导致内存膨胀；Code Review 与单测须强制校验 Label 集合固定。
- **回滚**：Metrics、Tracing、WeCom Alert 均配备独立开关，关闭配置即退化为零开销 `Noop` 实现，不影响核心交易与认证链路。
