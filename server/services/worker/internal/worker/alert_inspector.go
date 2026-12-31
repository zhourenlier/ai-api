package worker

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"sync"
	"time"

	"project.com/conf"
	defaultdata "project.com/data/default"
	"project.com/pkg/alert"
	"project.com/pkg/observability"
)

// outboxStatsReader 定义 Worker 告警巡检所需的只读 Outbox 统计窄接口。
type outboxStatsReader interface {
	Stats(ctx context.Context, productID *int) ([]defaultdata.OutboxStatGroup, error)
}

// alertInspector 周期巡检 Outbox 死信/积压、短信发送失败增量与死信队列增量，超阈值通过企业微信告警。
type alertInspector struct {
	cfg            conf.AlertInspectConfig
	outbox         outboxStatsReader
	metrics        *observability.Metrics
	notifier       *alert.Notifier
	logger         *slog.Logger
	mu             sync.Mutex
	lastSMSFailure uint64
	lastDLQCount   uint64
}

// newAlertInspector 创建 Worker 内置巡检告警器。
func newAlertInspector(
	cfg conf.AlertInspectConfig,
	outbox outboxStatsReader,
	metrics *observability.Metrics,
	notifier *alert.Notifier,
	logger *slog.Logger,
) *alertInspector {
	if logger == nil {
		logger = slog.Default()
	}
	return &alertInspector{
		cfg:      cfg,
		outbox:   outbox,
		metrics:  metrics,
		notifier: notifier,
		logger:   logger,
	}
}

// Run 按配置周期持续巡检运行健康状态，直到上下文取消。
func (i *alertInspector) Run(ctx context.Context) error {
	if i == nil || i.notifier == nil {
		return nil
	}
	interval := i.cfg.Interval
	if interval <= 0 {
		interval = time.Minute
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	i.InspectOnce(ctx)
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			i.InspectOnce(ctx)
		}
	}
}

// InspectOnce 执行单次全量巡检（刷新 Outbox Prometheus Gauge 并按阈值触发告警），返回本次触发发送的告警数。
func (i *alertInspector) InspectOnce(ctx context.Context) int {
	if i == nil {
		return 0
	}
	sent := 0
	sent += i.inspectOutbox(ctx)
	sent += i.inspectMetricDeltas(ctx)
	return sent
}

// inspectOutbox 统计主库 outbox_events 待补发与死信记录数，更新 Gauge 并在超阈值时告警。
func (i *alertInspector) inspectOutbox(ctx context.Context) int {
	if i.outbox == nil {
		return 0
	}
	groups, err := i.outbox.Stats(ctx, nil)
	if err != nil {
		i.logger.Warn("alert inspector query outbox stats failed", "error", err)
		return 0
	}
	var pendingTotal, deadTotal int
	for _, g := range groups {
		pendingTotal += g.PendingCount
		deadTotal += g.DeadCount
	}
	i.metrics.SetGauge(observability.OutboxPendingGauge, float64(pendingTotal))
	i.metrics.SetGauge(observability.OutboxDeadGauge, float64(deadTotal))

	sent := 0
	if deadTotal > 0 {
		ok, _ := i.notifier.Notify(ctx, alert.Alert{
			Key:      "worker:outbox:dead",
			Title:    "Outbox 存在死信消息（待人工介入）",
			Severity: alert.SeverityCritical,
			Service:  "worker",
			Summary:  fmt.Sprintf("主库 outbox_events 当前存在 %d 条 dead 记录，请排查 RabbitMQ 或下游消费异常。", deadTotal),
			Fields: map[string]string{
				"dead_count":    strconv.Itoa(deadTotal),
				"pending_count": strconv.Itoa(pendingTotal),
			},
		})
		if ok {
			sent++
		}
	}
	if i.cfg.OutboxPendingThreshold > 0 && pendingTotal >= i.cfg.OutboxPendingThreshold {
		ok, _ := i.notifier.Notify(ctx, alert.Alert{
			Key:      "worker:outbox:pending_backlog",
			Title:    "Outbox 待补发队列积压告警",
			Severity: alert.SeverityWarning,
			Service:  "worker",
			Summary:  fmt.Sprintf("主库 outbox_events 待补发消息已达 %d 条（阈值 %d）。", pendingTotal, i.cfg.OutboxPendingThreshold),
			Fields: map[string]string{
				"pending_count": strconv.Itoa(pendingTotal),
				"threshold":     strconv.Itoa(i.cfg.OutboxPendingThreshold),
			},
		})
		if ok {
			sent++
		}
	}
	return sent
}

// inspectMetricDeltas 计算窗口期内短信发送失败与死信队列增量，超阈值时触发告警。
func (i *alertInspector) inspectMetricDeltas(ctx context.Context) int {
	if i.metrics == nil {
		return 0
	}
	smsNow := i.metrics.Value(observability.SMSDispatchedFailures)
	dlqNow := i.metrics.Value(observability.MessagesDeadLettered)

	i.mu.Lock()
	smsDelta := smsNow - i.lastSMSFailure
	dlqDelta := dlqNow - i.lastDLQCount
	i.lastSMSFailure = smsNow
	i.lastDLQCount = dlqNow
	i.mu.Unlock()

	sent := 0
	if i.cfg.SMSFailureThreshold > 0 && smsDelta >= i.cfg.SMSFailureThreshold {
		ok, _ := i.notifier.Notify(ctx, alert.Alert{
			Key:      "worker:sms:dispatch_failures",
			Title:    "短信网关连续发送失败告警",
			Severity: alert.SeverityWarning,
			Service:  "worker",
			Summary:  fmt.Sprintf("巡检窗口内短信发送失败 %d 次（阈值 %d），请检查云厂商余额/签名/模板配置。", smsDelta, i.cfg.SMSFailureThreshold),
			Fields: map[string]string{
				"window_failures": strconv.FormatUint(smsDelta, 10),
				"total_failures":  strconv.FormatUint(smsNow, 10),
			},
		})
		if ok {
			sent++
		}
	}
	if i.cfg.DLQThreshold > 0 && dlqDelta >= i.cfg.DLQThreshold {
		ok, _ := i.notifier.Notify(ctx, alert.Alert{
			Key:      "worker:mq:dlq_growth",
			Title:    "RabbitMQ 消费死信队列增长告警",
			Severity: alert.SeverityCritical,
			Service:  "worker",
			Summary:  fmt.Sprintf("巡检窗口内新增 %d 条进入死信队列的消息，请及时排查消费失败原因。", dlqDelta),
			Fields: map[string]string{
				"window_dlq": strconv.FormatUint(dlqDelta, 10),
				"total_dlq":  strconv.FormatUint(dlqNow, 10),
			},
		})
		if ok {
			sent++
		}
	}
	return sent
}
