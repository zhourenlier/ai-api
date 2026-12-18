// Package relay 负责扫描主库失败兜底 Outbox 并以指数退避策略向 RabbitMQ 补发消息。
package relay

import (
	"context"
	"log/slog"
	"time"

	"project.com/conf"
	"project.com/pkg/messaging"
	"project.com/pkg/observability"
)

// Record 描述补发程序从主库 Outbox 领取的单条待发送消息。
type Record struct {
	ID         int
	MessageID  string
	EventType  string
	ProductID  *int
	Exchange   string
	RoutingKey string
	Headers    string
	Body       string
	Source     string
	Attempts   int
}

// Store 定义主库 Outbox 加锁领取与状态回写的窄接口，解耦数据层与 Ent 实现。
type Store interface {
	ClaimAndProcess(ctx context.Context, limit int, fn func(context.Context, Record) (sent bool, nextRetry time.Time, dead bool, lastErr string)) (int, error)
}

// RawPublisher 定义原样确认发布接口，补发失败时不再次写入 Outbox。
type RawPublisher interface {
	PublishRawConfirmed(ctx context.Context, raw messaging.RawMessage) error
}

// Relay 维护主库 Outbox 定时轮询补发循环与退避策略。
type Relay struct {
	cfg       conf.Outbox
	store     Store
	publisher RawPublisher
	logger    *slog.Logger
	metrics   *observability.Metrics
}

// NewRelay 创建主库 Outbox 补发执行器。
func NewRelay(cfg conf.Outbox, store Store, publisher RawPublisher, logger *slog.Logger, metrics *observability.Metrics) *Relay {
	if cfg.PollInterval <= 0 {
		cfg.PollInterval = 2 * time.Second
	}
	if cfg.BatchSize <= 0 {
		cfg.BatchSize = 100
	}
	if cfg.MaxAttempts <= 0 {
		cfg.MaxAttempts = 20
	}
	if logger == nil {
		logger = slog.Default()
	}
	if metrics == nil {
		metrics = observability.NewMetrics()
	}
	return &Relay{
		cfg:       cfg,
		store:     store,
		publisher: publisher,
		logger:    logger,
		metrics:   metrics,
	}
}

// Run 启动周期性主库 Outbox 补发循环，直到上下文取消并等待当前批次安全结束。
func (r *Relay) Run(ctx context.Context) error {
	if !r.cfg.RelayEnabled {
		r.logger.Info("outbox relay disabled by configuration")
		return nil
	}
	ticker := time.NewTicker(r.cfg.PollInterval)
	defer ticker.Stop()

	for {
		if _, err := r.ProcessBatch(ctx); err != nil && ctx.Err() == nil {
			r.logger.Error("outbox relay batch failed", "code", "OUTBOX_RELAY_FAILED", "error", err)
		}
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
}

// ProcessBatch 执行单批次主库 Outbox 领取与补发，返回本批处理的记录数量。
func (r *Relay) ProcessBatch(ctx context.Context) (int, error) {
	return r.store.ClaimAndProcess(ctx, r.cfg.BatchSize, func(batchCtx context.Context, rec Record) (bool, time.Time, bool, string) {
		started := time.Now()
		err := r.publisher.PublishRawConfirmed(batchCtx, messaging.RawMessage{
			Exchange:    rec.Exchange,
			RoutingKey:  rec.RoutingKey,
			MessageID:   rec.MessageID,
			EventType:   rec.EventType,
			HeadersJSON: rec.Headers,
			Body:        rec.Body,
		})
		productID := 0
		if rec.ProductID != nil {
			productID = *rec.ProductID
		}
		if err == nil {
			r.metrics.Increment(observability.OutboxRelayed)
			r.logger.Info("outbox.relayed",
				"outbox_id", rec.ID,
				"message_id", rec.MessageID,
				"event_type", rec.EventType,
				"product_id", productID,
				"source", rec.Source,
				"attempt", rec.Attempts+1,
				"duration_ms", time.Since(started).Milliseconds(),
			)
			return true, time.Time{}, false, ""
		}

		nextAttempt := rec.Attempts + 1
		if nextAttempt >= r.cfg.MaxAttempts {
			r.metrics.Increment(observability.OutboxDead)
			r.logger.Error("outbox.dead",
				"outbox_id", rec.ID,
				"message_id", rec.MessageID,
				"event_type", rec.EventType,
				"product_id", productID,
				"source", rec.Source,
				"attempt", nextAttempt,
				"code", "OUTBOX_MESSAGE_DEAD",
				"duration_ms", time.Since(started).Milliseconds(),
				"error", err,
			)
			return false, time.Now(), true, err.Error()
		}

		delay := BackoffDuration(nextAttempt)
		r.metrics.Increment(observability.OutboxRelayFailures)
		r.logger.Warn("outbox.relay_failed",
			"outbox_id", rec.ID,
			"message_id", rec.MessageID,
			"event_type", rec.EventType,
			"product_id", productID,
			"source", rec.Source,
			"attempt", nextAttempt,
			"next_retry_seconds", int(delay.Seconds()),
			"code", "OUTBOX_RELAY_FAILED",
			"duration_ms", time.Since(started).Milliseconds(),
			"error", err,
		)
		return false, time.Now().Add(delay), false, err.Error()
	})
}

// BackoffDuration 按失败次数返回递进退避时长（10s → 30s → 1m → 5m → 10m → 上限 30m）。
func BackoffDuration(attempt int) time.Duration {
	schedule := []time.Duration{
		10 * time.Second,
		30 * time.Second,
		1 * time.Minute,
		5 * time.Minute,
		10 * time.Minute,
		30 * time.Minute,
	}
	if attempt <= 1 {
		return schedule[0]
	}
	idx := attempt - 1
	if idx >= len(schedule) {
		return schedule[len(schedule)-1]
	}
	return schedule[idx]
}
