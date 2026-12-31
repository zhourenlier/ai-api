# Prometheus 监控与告警规则模板（`server/deploy/monitoring`）

本目录提供配套 `OBSERVABILITY-001` 的外部 Prometheus 告警规则模板，本仓库不包含 Prometheus/Grafana 容器编排，供运维侧直接导入既有监控平台：

- `alerts.yml`：内置 8 条核心商用告警规则（HTTP 5xx 飙升、P99 延迟、Outbox 死信/积压、MQ DLQ 增长、短信发送连续失败、限流 Redis 降级、主库连接池耗尽）。
- 各服务默认独立内网指标抓取地址：`api` (`127.0.0.1:9000/metrics`)、`admin` (`127.0.0.1:9001/metrics`)、`common` (`127.0.0.1:9002/metrics`)、`worker` (`127.0.0.1:9003/metrics`)。
