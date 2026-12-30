package point

import (
	"context"
	stdsql "database/sql"
	"time"

	sharedmodel "project.com/model"
)

// HistoryPurgeResult 描述单批次历史积分操作单与死批次物理清理的统计结果。
type HistoryPurgeResult struct {
	DeletedOps     int64
	DeletedBuckets int64
}

// PurgeExpiredOpsBatch 分批物理删除超过保留期（默认 180 天）的终态积分操作单：
// 严格保留 Pending/Frozen 活跃单，并保护尚未结清欠额或待置换永久分的订单退款单。
func PurgeExpiredOpsBatch(ctx context.Context, sqlDB *stdsql.DB, cutoff time.Time, limit int) (int64, error) {
	if sqlDB == nil {
		return 0, nil
	}
	if limit <= 0 {
		limit = 500
	}
	res, err := sqlDB.ExecContext(
		ctx,
		`DELETE FROM "user_point_ops"
		 WHERE "id" IN (
			SELECT "id"
			FROM "user_point_ops"
			WHERE "status" IN ($1, $2, $3)
			  AND "completed_at" IS NOT NULL
			  AND "completed_at" <= $4
			  AND NOT ("biz_type" = $5 AND "actual_centi" < "points_centi")
			  AND "swap_perm_pending_centi" = 0
			LIMIT $6
		 )`,
		sharedmodel.PointOpStatusSucceeded,
		sharedmodel.PointOpStatusFailed,
		sharedmodel.PointOpStatusCancelled,
		cutoff,
		sharedmodel.PointBizOrderRefund,
		limit,
	)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// PurgeInactiveTempBucketsBatch 分批物理删除超过保留期（默认 180 天）且已过期/已耗尽、无冻结占用的普通临时积分死批次；
// 永久积分唯一单行（point_type=1）与活动积分唯一单行（biz_type=4）永久保留绝不删除。
func PurgeInactiveTempBucketsBatch(ctx context.Context, sqlDB *stdsql.DB, cutoff time.Time, limit int) (int64, error) {
	if sqlDB == nil {
		return 0, nil
	}
	if limit <= 0 {
		limit = 500
	}
	res, err := sqlDB.ExecContext(
		ctx,
		`DELETE FROM "user_points"
		 WHERE ("id", "user_id") IN (
			SELECT "id", "user_id"
			FROM "user_points"
			WHERE "point_type" = $1
			  AND "biz_type" <> $2
			  AND "status" IN ($3, $4)
			  AND "balance_centi" = 0
			  AND "frozen_centi" = 0
			  AND "updated_at" <= $5
			LIMIT $6
		 )`,
		sharedmodel.PointTypeTemporary,
		sharedmodel.PointBizActivity,
		sharedmodel.PointBucketStatusExpired,
		sharedmodel.PointBucketStatusExhausted,
		cutoff,
		limit,
	)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
