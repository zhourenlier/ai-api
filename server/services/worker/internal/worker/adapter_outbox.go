package worker

import (
	"context"
	"time"

	defaultdata "project.com/data/default"
	"project.com/services/worker/relay"
)

type outboxRelayStoreAdapter struct {
	outbox *defaultdata.OutboxEventProvider
}

// ClaimAndProcess 适配主库 Outbox Provider 为 Relay 所需的加锁领取窄接口。
func (a *outboxRelayStoreAdapter) ClaimAndProcess(ctx context.Context, limit int, fn func(context.Context, relay.Record) (bool, time.Time, bool, string)) (int, error) {
	return a.outbox.ClaimPendingAndProcess(ctx, limit, func(batchCtx context.Context, rec defaultdata.OutboxRecord) (bool, time.Time, bool, string) {
		return fn(batchCtx, relay.Record{
			ID:         rec.ID,
			MessageID:  rec.MessageID,
			EventType:  rec.EventType,
			ProductID:  rec.ProductID,
			Exchange:   rec.Exchange,
			RoutingKey: rec.RoutingKey,
			Headers:    rec.Headers,
			Body:       rec.Body,
			Source:     rec.Source,
			Attempts:   rec.Attempts,
		})
	})
}
