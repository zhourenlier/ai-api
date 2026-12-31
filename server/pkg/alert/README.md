# 主动运维告警包（`server/pkg/alert`）

本包提供统一的主动告警调度抽象，供 Worker 定时巡检及后续业务域（如财务对账差异、工单 SLA 超时）直接复用：

- **`alert.go`**：标准化 `Alert` 模型、`Sender` 与 `Deduplicator` 窄接口以及 `SanitizeWebhookURL` 凭证脱敏函数。
- **`wecom_sender.go`**：纯 Go 标准库实现的企业微信群机器人 Markdown 告警发送器，生产环境强制校验官方 HTTPS 域名并禁止 30x 重定向。
- **`log_sender.go`**：未配置 Webhook 时的默认日志桩实现（`alert.dispatched`）。
- **`dispatcher.go`**：`Notifier` 编排总开关、静默窗口防风暴去重与 Prometheus 指标埋点（`alert_sent_total`、`alert_send_failures_total`、`alert_suppressed_total`）。
