package point

import (
	"context"
	stdsql "database/sql"
	"time"

	"entgo.io/ent/dialect/sql"
	"project.com/data/product/ent"
	"project.com/data/product/ent/predicate"
	"project.com/data/product/ent/user"
	"project.com/data/product/ent/userpoint"
	"project.com/data/product/ent/userpointop"
	sharedmodel "project.com/model"
)

// UserPointProvider 封装 user_points 表的实时汇总、批次列表、用户锚点行锁及每日到期批次归零操作。
type UserPointProvider struct {
	client *ent.Client
	sqlDB  *stdsql.DB
}

// NewUserPointProvider 基于产品子库 Ent 客户端与可选底层连接池构造会员积分批次 Provider。
func NewUserPointProvider(client *ent.Client, sqlDB ...*stdsql.DB) *UserPointProvider {
	var pool *stdsql.DB
	if len(sqlDB) > 0 {
		pool = sqlDB[0]
	}
	return &UserPointProvider{client: client, sqlDB: pool}
}

// LockUserAnchor 在事务内锁定目标用户主表行作为单用户积分并发互斥锚点，彻底杜绝多批次交叉加锁死锁。
func (p *UserPointProvider) LockUserAnchor(ctx context.Context, userID int) error {
	_, err := p.client.User.Query().
		Where(
			user.IDEQ(userID),
			predicate.User(func(s *sql.Selector) { s.ForUpdate() }),
		).
		Only(ctx)
	return err
}

// GetSummary 计算单个用户当前的实时有效积分汇总（自动过滤已过期临时积分并扣除在途 pending 扣费）。
func (p *UserPointProvider) GetSummary(ctx context.Context, userID int, now time.Time) (BalanceSummary, error) {
	buckets, err := p.client.UserPoint.Query().
		Where(
			userpoint.UserIDEQ(userID),
			userpoint.StatusEQ(sharedmodel.PointBucketStatusActive),
			userpoint.BalanceCentiGT(0),
		).
		Order(ent.Asc(userpoint.FieldExpireAt), ent.Asc(userpoint.FieldID)).
		All(ctx)
	if err != nil {
		return BalanceSummary{}, err
	}
	var pendingValues []int64
	err = p.client.UserPointOp.Query().
		Where(
			userpointop.UserIDEQ(userID),
			userpointop.OpTypeEQ(sharedmodel.PointOpTypeDeduct),
			userpointop.StatusEQ(sharedmodel.PointOpStatusPending),
		).
		Select(userpointop.FieldPointsCenti).
		Scan(ctx, &pendingValues)
	if err != nil {
		return BalanceSummary{}, err
	}
	var pendingTotal int64
	for _, v := range pendingValues {
		if v > 0 {
			pendingTotal += v
		}
	}
	return aggregateSummary(buckets, pendingTotal, now), nil
}

// ListBucketsByUser 查询单个用户的积分批次记录（永久单行 + 活动单行 + 临时批次），按永久置顶与过期时间排序。
func (p *UserPointProvider) ListBucketsByUser(ctx context.Context, userID int, includeInactive bool) ([]*ent.UserPoint, error) {
	query := p.client.UserPoint.Query().Where(userpoint.UserIDEQ(userID))
	if !includeInactive {
		query = query.Where(
			userpoint.StatusEQ(sharedmodel.PointBucketStatusActive),
			userpoint.BalanceCentiGT(0),
		)
	}
	return query.Order(
		ent.Asc(userpoint.FieldPointType),
		ent.Asc(userpoint.FieldExpireAt),
		ent.Asc(userpoint.FieldID),
	).All(ctx)
}

// ListBucketsPaged 分页查询单个用户的积分批次记录（默认仅有效批次，includeInactive=true 包含已过期/已耗尽历史批次）。
func (p *UserPointProvider) ListBucketsPaged(
	ctx context.Context,
	userID int,
	includeInactive bool,
	page, pageSize int,
) ([]*ent.UserPoint, int, error) {
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 20
	}
	query := p.client.UserPoint.Query().Where(userpoint.UserIDEQ(userID))
	if !includeInactive {
		query = query.Where(
			userpoint.StatusEQ(sharedmodel.PointBucketStatusActive),
			userpoint.BalanceCentiGT(0),
		)
	}
	total, err := query.Clone().Count(ctx)
	if err != nil || total == 0 {
		return []*ent.UserPoint{}, total, err
	}
	items, err := query.Order(
		ent.Asc(userpoint.FieldPointType),
		ent.Asc(userpoint.FieldExpireAt),
		ent.Asc(userpoint.FieldID),
	).Offset((page - 1) * pageSize).Limit(pageSize).All(ctx)
	return items, total, err
}

// ExpireDueBucketsBatch 分批扫描已过自然有效期的临时/活动积分批次（使用 SKIP LOCKED 避让实时交易），
// 仅将未冻结的自由余额归零并写入当年到期失效流水，保留冻结中份额交由后续结算或解冻统一闭环。
func (p *UserPointProvider) ExpireDueBucketsBatch(ctx context.Context, now time.Time, limit int) (int64, []int, error) {
	if limit <= 0 {
		limit = 200
	}
	dueList, err := p.client.UserPoint.Query().
		Where(
			userpoint.PointTypeEQ(sharedmodel.PointTypeTemporary),
			userpoint.StatusEQ(sharedmodel.PointBucketStatusActive),
			userpoint.BalanceCentiGT(0),
			userpoint.ExpireAtLTE(now),
			predicate.UserPoint(func(s *sql.Selector) { s.ForUpdate(sql.WithLockAction(sql.SkipLocked)) }),
		).
		Order(ent.Asc(userpoint.FieldExpireAt), ent.Asc(userpoint.FieldID)).
		Limit(limit).
		All(ctx)
	if err != nil || len(dueList) == 0 {
		return 0, nil, err
	}
	logs := NewUserPointLogProvider(p.client, p.sqlDB)
	var count int64
	seenUsers := make(map[int]struct{}, len(dueList))
	affectedUsers := make([]int, 0, len(dueList))
	for _, bucket := range dueList {
		expiredCenti := bucket.BalanceCenti - bucket.FrozenCenti
		if expiredCenti <= 0 {
			continue
		}
		remainFrozen := bucket.FrozenCenti
		nextStatus := sharedmodel.PointBucketStatusExpired
		if remainFrozen > 0 || bucket.BizType == sharedmodel.PointBizActivity {
			// 存在未结算冻结额或活动积分唯一单行时保持活跃桶结构，避免后续结算或活动发放冲突。
			nextStatus = sharedmodel.PointBucketStatusActive
		}
		if err := p.client.UserPoint.Update().
			Where(userpoint.UserIDEQ(bucket.UserID), userpoint.IDEQ(bucket.ID)).
			SetBalanceCenti(remainFrozen).
			SetStatus(nextStatus).
			SetUpdatedAt(now).
			Exec(ctx); err != nil {
			return count, affectedUsers, err
		}
		if err := logs.Append(ctx, LogCreateInput{
			UserID:                  bucket.UserID,
			BucketID:                bucket.ID,
			PointType:               bucket.PointType,
			BizType:                 sharedmodel.PointBizExpire,
			Direction:               sharedmodel.PointDirectionOut,
			PointsCenti:             expiredCenti,
			BucketBalanceAfterCenti: remainFrozen,
			Scene:                   "point_expire",
			Remark:                  "临时积分到期自动失效",
			OperatorType:            sharedmodel.PointOperatorScheduler,
			CreatedAt:               now,
		}); err != nil {
			return count, affectedUsers, err
		}
		if _, ok := seenUsers[bucket.UserID]; !ok {
			seenUsers[bucket.UserID] = struct{}{}
			affectedUsers = append(affectedUsers, bucket.UserID)
		}
		count++
	}
	return count, affectedUsers, nil
}

// aggregateSummary 基于有效批次、桶级冻结额与在途待扣总额汇总用户实时可用、永久、临时、活动、冻结积分及最近到期提醒。
func aggregateSummary(buckets []*ent.UserPoint, pendingDeductCenti int64, now time.Time) BalanceSummary {
	out := BalanceSummary{PendingDeductCenti: pendingDeductCenti}
	for _, b := range buckets {
		if b.FrozenCenti > 0 {
			out.FrozenCenti += b.FrozenCenti
		}
		freeCenti := b.BalanceCenti - b.FrozenCenti
		if !sharedmodel.IsPointBucketAvailable(b.PointType, freeCenti, b.ExpireAt, now) {
			continue
		}
		if b.PointType == sharedmodel.PointTypePermanent {
			out.PermanentCenti += freeCenti
			continue
		}
		out.TemporaryCenti += freeCenti
		if b.BizType == sharedmodel.PointBizActivity {
			out.ActivityCenti += freeCenti
		}
		if b.ExpireAt != nil {
			if out.NearestExpireAt == nil {
				t := *b.ExpireAt
				out.NearestExpireAt = &t
				out.NearestExpireCenti = freeCenti
			} else if b.ExpireAt.Equal(*out.NearestExpireAt) {
				out.NearestExpireCenti += freeCenti
			}
		}
	}
	totalEffective := out.PermanentCenti + out.TemporaryCenti
	if totalEffective > out.PendingDeductCenti {
		out.AvailableCenti = totalEffective - out.PendingDeductCenti
	}
	return out
}
