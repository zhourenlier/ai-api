package worker

import (
	"context"

	defaultdata "project.com/data/default"
	productdata "project.com/data/product"
	"project.com/pkg/messaging"
)

type productUserEventStoreAdapter struct {
	products *defaultdata.ProductProvider
	manager  *productdata.ProductDBManager
}

// RecordUserRegisteredIdempotent 按整数 productID 连接对应产品子库，并在同库事务内完成幂等写入。
func (a *productUserEventStoreAdapter) RecordUserRegisteredIdempotent(ctx context.Context, productID int, consumerName, messageID string, _ messaging.ProductUserRegisteredPayload) (bool, error) {
	db, err := resolveReadyProductDB(ctx, a.products, a.manager, productID)
	if err != nil {
		return false, err
	}
	var duplicate bool
	err = db.WithTx(ctx, func(txDB *productdata.ProductData) error {
		inserted, markErr := txDB.ProcessedMessages().MarkProcessed(ctx, consumerName, messageID)
		if markErr != nil {
			return markErr
		}
		duplicate = !inserted
		return nil
	})
	return duplicate, err
}
