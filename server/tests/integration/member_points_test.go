//go:build integration

package integration

import (
	"context"
	stdsql "database/sql"
	"errors"
	"fmt"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	_ "github.com/jackc/pgx/v5/stdlib"
	productdata "project.com/data/product"
	"project.com/data/product/ent"
	"project.com/data/product/ent/userpoint"
	"project.com/data/product/ent/userpointop"
	pointdata "project.com/data/product/point"
	sharedmodel "project.com/model"
)

// TestMemberPointsLedgerIntegrationSuite 在真实 PostgreSQL 产品子库上端到端验证会员积分全量 11 组核心与极端对抗场景。
// 运行方式：RUN_INTEGRATION=1 PRODUCT_DATABASE_DSN="postgres://..." go -C server test -tags=integration -race -v -run TestMemberPointsLedgerIntegrationSuite ./tests/integration/...
func TestMemberPointsLedgerIntegrationSuite(t *testing.T) {
	if os.Getenv("RUN_INTEGRATION") != "1" {
		t.Skip("set RUN_INTEGRATION=1 and PRODUCT_DATABASE_DSN (or DATABASE_DSN) to run real PostgreSQL points integration tests")
	}
	dsn := os.Getenv("PRODUCT_DATABASE_DSN")
	if dsn == "" {
		dsn = os.Getenv("DATABASE_DSN")
	}
	if dsn == "" {
		t.Fatal("PRODUCT_DATABASE_DSN or DATABASE_DSN is required for points integration tests")
	}

	sqlDB, err := stdsql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open product db: %v", err)
	}
	defer func() { _ = sqlDB.Close() }()
	sqlDB.SetMaxOpenConns(20)
	sqlDB.SetMaxIdleConns(10)

	ctx := context.Background()
	if err := sqlDB.PingContext(ctx); err != nil {
		t.Fatalf("ping product db: %v", err)
	}
	client := ent.NewClient(ent.Driver(entsql.OpenDB(dialect.Postgres, sqlDB)))
	defer func() { _ = client.Close() }()

	now := time.Now().UTC().Truncate(time.Second)
	loc := productdata.ResolvePartitionLocation("Asia/Shanghai")
	if _, err := productdata.EnsureYearlyPointLogTables(ctx, sqlDB, loc, now, productdata.DefaultPartitionAheadYears); err != nil {
		t.Fatalf("EnsureYearlyPointLogTables: %v", err)
	}

	t.Run("01_YearlyIndependentTables_20HashPartitions_And_ProcessedMessagesPurge", func(t *testing.T) {
		uid := createTestPointUser(t, ctx, client, sqlDB)
		// 1. 重复预建幂等不报错且新建数为 0
		created, err := productdata.EnsureYearlyPointLogTables(ctx, sqlDB, loc, now, productdata.DefaultPartitionAheadYears)
		if err != nil || created != 0 {
			t.Fatalf("expected idempotent EnsureYearlyPointLogTables created=0, got %d err=%v", created, err)
		}
		thisYear := now.In(loc).Year()
		nextYear := thisYear + 1

		// 校验 user_point_logs_YYYY 为顶层独立普通表（relkind='r' 且 relispartition=false），不存在分区父表 user_point_logs
		for _, yr := range []int{thisYear, nextYear} {
			var relkind string
			var isPart bool
			tbl := fmt.Sprintf("user_point_logs_%04d", yr)
			if err := sqlDB.QueryRowContext(ctx, `SELECT relkind::text, relispartition FROM pg_class WHERE relname = $1`, tbl).Scan(&relkind, &isPart); err != nil {
				t.Fatalf("inspect %s: %v", tbl, err)
			}
			if relkind != "r" || isPart {
				t.Fatalf("expected %s to be independent top-level table (relkind=r, relispartition=false), got relkind=%s isPart=%v", tbl, relkind, isPart)
			}
		}

		// 校验 user_points 与 user_coupons 均已拆分为 20 个 Hash 子分区
		for _, parent := range []string{"user_points", "user_coupons"} {
			var partCnt int
			if err := sqlDB.QueryRowContext(ctx, `
				SELECT COUNT(*)
				FROM pg_inherits i
				JOIN pg_class p ON i.inhparent = p.oid
				WHERE p.relname = $1`, parent).Scan(&partCnt); err != nil || partCnt != 20 {
				t.Fatalf("expected %s to have 20 hash partitions, got %d err=%v", parent, partCnt, err)
			}
		}

		tThis := time.Date(thisYear, time.June, 15, 10, 0, 0, 0, loc)
		tNext := time.Date(nextYear, time.February, 1, 10, 0, 0, 0, loc)
		withPointTx(t, ctx, client, func(tx *ent.Client) error {
			if _, _, err := pointdata.GrantDirectTx(ctx, tx, pointdata.DirectGrantInput{
				UserID: uid, PointType: sharedmodel.PointTypePermanent, BizType: sharedmodel.PointBizSystemGrant,
				PointsCenti: 1050, Scene: "y1", Remark: "当年入账", SQLDB: sqlDB, Now: tThis,
			}); err != nil {
				return err
			}
			_, _, err := pointdata.GrantDirectTx(ctx, tx, pointdata.DirectGrantInput{
				UserID: uid, PointType: sharedmodel.PointTypePermanent, BizType: sharedmodel.PointBizSystemGrant,
				PointsCenti: 2025, Scene: "y2", Remark: "跨年入账", SQLDB: sqlDB, Now: tNext,
			})
			return err
		})

		logsProv := pointdata.NewUserPointLogProvider(client, sqlDB).WithLocation(loc)
		rowsThis, totalThis, err := logsProv.List(ctx, pointdata.LogListFilter{Year: thisYear, UserID: uid})
		if err != nil || totalThis != 1 || len(rowsThis) != 1 {
			t.Fatalf("expected 1 log in %d independent table, got total=%d err=%v", thisYear, totalThis, err)
		}
		rowsNext, totalNext, err := logsProv.List(ctx, pointdata.LogListFilter{Year: nextYear, UserID: uid})
		if err != nil || totalNext != 1 || len(rowsNext) != 1 {
			t.Fatalf("expected 1 log in %d independent table, got total=%d err=%v", nextYear, totalNext, err)
		}
		// 未创建的远期/历史年份表查询优雅返回空
		emptyRows, emptyTotal, err := logsProv.List(ctx, pointdata.LogListFilter{Year: 2099, UserID: uid})
		if err != nil || emptyTotal != 0 || len(emptyRows) != 0 {
			t.Fatalf("expected empty result for non-existent year table, got total=%d err=%v", emptyTotal, err)
		}

		// 校验 processed_messages 30 天保留期清理
		oldMsgID := fmt.Sprintf("it-old-msg-%d", uid)
		freshMsgID := fmt.Sprintf("it-fresh-msg-%d", uid)
		_, _ = sqlDB.ExecContext(ctx, `INSERT INTO processed_messages (consumer, message_id, processed_at) VALUES ('it_test', $1, $2), ('it_test', $3, $4)`,
			oldMsgID, now.AddDate(0, 0, -35), freshMsgID, now.AddDate(0, 0, -5))
		t.Cleanup(func() {
			_, _ = sqlDB.ExecContext(ctx, `DELETE FROM processed_messages WHERE consumer = 'it_test' AND message_id IN ($1, $2)`, oldMsgID, freshMsgID)
		})
		pd := productdata.NewProductData(1, client, sqlDB)
		purged, err := pd.ProcessedMessages().PurgeBefore(ctx, now.AddDate(0, 0, -30), 100)
		if err != nil || purged < 1 {
			t.Fatalf("expected processed_messages PurgeBefore >= 1, got %d err=%v", purged, err)
		}
		stillFresh, err := pd.ProcessedMessages().IsProcessed(ctx, "it_test", freshMsgID)
		if err != nil || !stillFresh {
			t.Fatalf("expected 5-day-old processed_message preserved, got %v err=%v", stillFresh, err)
		}
	})

	t.Run("02_PermanentSingleRow_TempMultiRow_ActivityCapResetAndRenewal", func(t *testing.T) {
		uid := createTestPointUser(t, ctx, client, sqlDB)
		setting := sharedmodel.PointsSetting{
			ActivityMaxPoints:  sharedmodel.PointAmountFromCenti(10000), // 100.00
			ActivityExpireDays: 30,
		}
		withPointTx(t, ctx, client, func(tx *ent.Client) error {
			// 连续 3 次永久积分发放必须严格合并在同一条记录
			for _, amt := range []int64{1000, 255, 745} {
				if _, _, err := pointdata.GrantDirectTx(ctx, tx, pointdata.DirectGrantInput{
					UserID: uid, PointType: sharedmodel.PointTypePermanent, BizType: sharedmodel.PointBizSystemGrant,
					PointsCenti: amt, Now: now,
				}); err != nil {
					return err
				}
			}
			// 2 笔普通临时积分生成 2 条独立批次
			exp1, exp2 := now.AddDate(0, 0, 5), now.AddDate(0, 0, 15)
			if _, _, err := pointdata.GrantDirectTx(ctx, tx, pointdata.DirectGrantInput{
				UserID: uid, PointType: sharedmodel.PointTypeTemporary, BizType: sharedmodel.PointBizPlanPurchase,
				PointsCenti: 500, ExpireAt: &exp1, SourceRef: "ORD-T1", Now: now,
			}); err != nil {
				return err
			}
			if _, _, err := pointdata.GrantDirectTx(ctx, tx, pointdata.DirectGrantInput{
				UserID: uid, PointType: sharedmodel.PointTypeTemporary, BizType: sharedmodel.PointBizPlanPurchase,
				PointsCenti: 800, ExpireAt: &exp2, SourceRef: "ORD-T2", Now: now,
			}); err != nil {
				return err
			}
			// 活动积分：首笔 99.25 + 次笔 2.50（封顶截断实加 0.75 至 100.00 并续期）+ 满额再发 5.00（实加 0 不续期）
			if _, a1, err := pointdata.GrantDirectTx(ctx, tx, pointdata.DirectGrantInput{
				UserID: uid, PointType: sharedmodel.PointTypeTemporary, BizType: sharedmodel.PointBizActivity,
				PointsCenti: 9925, ActivitySetting: setting, Now: now,
			}); err != nil || a1 != 9925 {
				return fmt.Errorf("first activity grant: actual=%d err=%v", a1, err)
			}
			if _, a2, err := pointdata.GrantDirectTx(ctx, tx, pointdata.DirectGrantInput{
				UserID: uid, PointType: sharedmodel.PointTypeTemporary, BizType: sharedmodel.PointBizActivity,
				PointsCenti: 250, ActivitySetting: setting, Now: now.Add(time.Hour),
			}); err != nil || a2 != 75 {
				return fmt.Errorf("capped activity grant: actual=%d err=%v", a2, err)
			}
			if _, a3, err := pointdata.GrantDirectTx(ctx, tx, pointdata.DirectGrantInput{
				UserID: uid, PointType: sharedmodel.PointTypeTemporary, BizType: sharedmodel.PointBizActivity,
				PointsCenti: 500, ActivitySetting: setting, Now: now.Add(2 * time.Hour),
			}); err != nil || a3 != 0 {
				return fmt.Errorf("at-cap activity grant should be 0: actual=%d err=%v", a3, err)
			}
			return nil
		})

		buckets, err := pointdata.NewUserPointProvider(client).ListBucketsByUser(ctx, uid, true)
		if err != nil {
			t.Fatalf("ListBucketsByUser: %v", err)
		}
		var permCnt, actCnt, tempCnt int
		for _, b := range buckets {
			if b.PointType == sharedmodel.PointTypePermanent {
				permCnt++
				if b.BalanceCenti != 2000 {
					t.Fatalf("expected permanent balance 2000, got %d", b.BalanceCenti)
				}
			} else if b.BizType == sharedmodel.PointBizActivity {
				actCnt++
				if b.BalanceCenti != 10000 || !b.ExpireAt.Equal(now.Add(time.Hour).AddDate(0, 0, 30)) {
					t.Fatalf("unexpected activity bucket: bal=%d exp=%v", b.BalanceCenti, b.ExpireAt)
				}
			} else {
				tempCnt++
			}
		}
		if permCnt != 1 || actCnt != 1 || tempCnt != 2 {
			t.Fatalf("expected 1 perm + 1 activity + 2 temp rows, got perm=%d act=%d temp=%d", permCnt, actCnt, tempCnt)
		}

		// 31 天后活动积分已自然过期，再发 12.50：旧 100.00 必须先清零记流水，最终余额 12.50（绝不复活成 112.50）
		afterExp := now.AddDate(0, 0, 35)
		withPointTx(t, ctx, client, func(tx *ent.Client) error {
			_, actual, err := pointdata.GrantDirectTx(ctx, tx, pointdata.DirectGrantInput{
				UserID: uid, PointType: sharedmodel.PointTypeTemporary, BizType: sharedmodel.PointBizActivity,
				PointsCenti: 1250, ActivitySetting: setting, Now: afterExp,
			})
			if err != nil || actual != 1250 {
				return fmt.Errorf("post-expiry activity grant: actual=%d err=%v", actual, err)
			}
			return nil
		})
		sum, err := pointdata.NewUserPointProvider(client).GetSummary(ctx, uid, afterExp)
		if err != nil || sum.ActivityCenti != 1250 {
			t.Fatalf("expected expired activity reset to 1250, got %+v err=%v", sum, err)
		}
	})

	t.Run("03_FEFO_DeductOrder_SkipExpired_And_SameTimeNearestExpireSum", func(t *testing.T) {
		uid := createTestPointUser(t, ctx, client, sqlDB)
		pastExp := now.Add(-time.Hour)
		sameEarlyExp := now.AddDate(0, 0, 2)
		lateExp := now.AddDate(0, 0, 20)
		actSetting := sharedmodel.PointsSetting{ActivityMaxPoints: 50000, ActivityExpireDays: 7}

		withPointTx(t, ctx, client, func(tx *ent.Client) error {
			// 已过期 50.00（应跳过）
			_, _, _ = pointdata.GrantDirectTx(ctx, tx, pointdata.DirectGrantInput{UserID: uid, PointType: 2, BizType: 3, PointsCenti: 5000, ExpireAt: &pastExp, Now: now})
			// 同刻最早到期两桶：10.25 + 5.25 = 15.50
			_, _, _ = pointdata.GrantDirectTx(ctx, tx, pointdata.DirectGrantInput{UserID: uid, PointType: 2, BizType: 3, PointsCenti: 1025, ExpireAt: &sameEarlyExp, Now: now})
			_, _, _ = pointdata.GrantDirectTx(ctx, tx, pointdata.DirectGrantInput{UserID: uid, PointType: 2, BizType: 3, PointsCenti: 525, ExpireAt: &sameEarlyExp, Now: now})
			// 活动池 20.50 (+7d)
			_, _, _ = pointdata.GrantDirectTx(ctx, tx, pointdata.DirectGrantInput{UserID: uid, PointType: 2, BizType: 4, PointsCenti: 2050, ActivitySetting: actSetting, Now: now})
			// 晚到期临时 15.00 (+20d)
			_, _, _ = pointdata.GrantDirectTx(ctx, tx, pointdata.DirectGrantInput{UserID: uid, PointType: 2, BizType: 3, PointsCenti: 1500, ExpireAt: &lateExp, Now: now})
			// 永久 100.00
			_, _, err := pointdata.GrantDirectTx(ctx, tx, pointdata.DirectGrantInput{UserID: uid, PointType: 1, BizType: 3, PointsCenti: 10000, Now: now})
			return err
		})

		sum, err := pointdata.NewUserPointProvider(client).GetSummary(ctx, uid, now)
		if err != nil {
			t.Fatalf("GetSummary: %v", err)
		}
		if sum.AvailableCenti != 15100 || sum.NearestExpireCenti != 1550 {
			t.Fatalf("expected available=15100 nearestExpire=1550, got %+v", sum)
		}

		// 扣 40.00 -> 扣尽同刻两桶(15.50) + 活动(20.50) + 晚临时(4.00)，永久(100.00)不动
		op1 := enqueueAndExecuteDeduct(t, ctx, client, sqlDB, uid, fmt.Sprintf("fefo-1-%d", uid), 4000, now)
		if op1.Status != sharedmodel.PointOpStatusSucceeded || len(op1.Allocations) != 4 {
			t.Fatalf("unexpected op1: status=%d allocs=%+v", op1.Status, op1.Allocations)
		}
		sumAfter1, _ := pointdata.NewUserPointProvider(client).GetSummary(ctx, uid, now)
		if sumAfter1.PermanentCenti != 10000 || sumAfter1.TemporaryCenti != 1100 || sumAfter1.ActivityCenti != 0 {
			t.Fatalf("after 40.00 deduct expected perm=10000 temp=1100 act=0, got %+v", sumAfter1)
		}

		// 再扣 21.00 -> 扣尽晚临时(11.00) + 永久(10.00)
		enqueueAndExecuteDeduct(t, ctx, client, sqlDB, uid, fmt.Sprintf("fefo-2-%d", uid), 2100, now)
		sumAfter2, _ := pointdata.NewUserPointProvider(client).GetSummary(ctx, uid, now)
		if sumAfter2.PermanentCenti != 9000 || sumAfter2.TemporaryCenti != 0 || sumAfter2.AvailableCenti != 9000 {
			t.Fatalf("after 21.00 deduct expected perm=9000 temp=0, got %+v", sumAfter2)
		}
	})

	t.Run("04_HighConcurrency_AntiOversell_And_SameKeyIdempotency_And_CrossUserConflict", func(t *testing.T) {
		uid := createTestPointUser(t, ctx, client, sqlDB)
		otherUID := createTestPointUser(t, ctx, client, sqlDB)
		withPointTx(t, ctx, client, func(tx *ent.Client) error {
			_, _, err := pointdata.GrantDirectTx(ctx, tx, pointdata.DirectGrantInput{
				UserID: uid, PointType: 1, BizType: 3, PointsCenti: 10000, Now: now,
			})
			return err
		})

		// 10 并发各扣 30.00（不同幂等键）：严格只允许 3 笔成功预占（共 90.00），其余 7 笔报 ErrInsufficientPoints
		var okCnt, insufCnt atomic.Int32
		var wg sync.WaitGroup
		for i := 0; i < 10; i++ {
			wg.Add(1)
			go func(idx int) {
				defer wg.Done()
				err := runPointTx(ctx, client, func(tx *ent.Client) error {
					_, e := pointdata.NewUserPointOpProvider(tx).EnqueueDeductTx(ctx, pointdata.EnqueueDeductInput{
						UserID: uid, IdempotencyKey: fmt.Sprintf("conc-%d-%d", uid, idx), PointsCenti: 3000, Now: now,
					})
					return e
				})
				if err == nil {
					okCnt.Add(1)
				} else if errors.Is(err, pointdata.ErrInsufficientPoints) {
					insufCnt.Add(1)
				}
			}(i)
		}
		wg.Wait()
		if okCnt.Load() != 3 || insufCnt.Load() != 7 {
			t.Fatalf("expected 3 succeeded & 7 insufficient, got ok=%d insuf=%d", okCnt.Load(), insufCnt.Load())
		}

		// 同用户 10 并发同幂等键：仅 1 笔新单、9 笔 Duplicate=true
		sharedKey := fmt.Sprintf("same-key-%d", uid)
		var freshCnt, dupCnt atomic.Int32
		for i := 0; i < 10; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				var res pointdata.EnqueueResult
				err := runPointTx(ctx, client, func(tx *ent.Client) error {
					var e error
					res, e = pointdata.NewUserPointOpProvider(tx).EnqueueDeductTx(ctx, pointdata.EnqueueDeductInput{
						UserID: uid, IdempotencyKey: sharedKey, PointsCenti: 500, Now: now,
					})
					return e
				})
				if err == nil {
					if res.Duplicate {
						dupCnt.Add(1)
					} else {
						freshCnt.Add(1)
					}
				}
			}()
		}
		wg.Wait()
		if freshCnt.Load() != 1 || dupCnt.Load() != 9 {
			t.Fatalf("expected 1 fresh & 9 duplicate, got fresh=%d dup=%d", freshCnt.Load(), dupCnt.Load())
		}

		// 跨用户复用同一幂等键必须返回 ErrPointUserMismatch
		err := runPointTx(ctx, client, func(tx *ent.Client) error {
			_, e := pointdata.NewUserPointOpProvider(tx).EnqueueDeductTx(ctx, pointdata.EnqueueDeductInput{
				UserID: otherUID, IdempotencyKey: sharedKey, PointsCenti: 500, Now: now,
			})
			return e
		})
		if !errors.Is(err, pointdata.ErrPointUserMismatch) {
			t.Fatalf("expected ErrPointUserMismatch for cross-user key reuse, got %v", err)
		}
	})

	t.Run("05_Refund_MultiStepPartialReverseOrder_And_ExceedGuard", func(t *testing.T) {
		uid := createTestPointUser(t, ctx, client, sqlDB)
		earlyExp, lateExp := now.AddDate(0, 0, 3), now.AddDate(0, 0, 10)
		var earlyID, lateID, permID int
		withPointTx(t, ctx, client, func(tx *ent.Client) error {
			var err error
			earlyID, _, err = pointdata.GrantDirectTx(ctx, tx, pointdata.DirectGrantInput{UserID: uid, PointType: 2, BizType: 3, PointsCenti: 1000, ExpireAt: &earlyExp, Now: now})
			if err != nil {
				return err
			}
			lateID, _, err = pointdata.GrantDirectTx(ctx, tx, pointdata.DirectGrantInput{UserID: uid, PointType: 2, BizType: 3, PointsCenti: 2000, ExpireAt: &lateExp, Now: now})
			if err != nil {
				return err
			}
			permID, _, err = pointdata.GrantDirectTx(ctx, tx, pointdata.DirectGrantInput{UserID: uid, PointType: 1, BizType: 3, PointsCenti: 1500, Now: now})
			return err
		})

		deductKey := fmt.Sprintf("part-deduct-%d", uid)
		enqueueAndExecuteDeduct(t, ctx, client, sqlDB, uid, deductKey, 4500, now)

		// 第 1 次部分回退 20.00 -> 逆序先退满永久(+15.00) + 晚临时(+5.00)
		enqueueAndExecuteRefund(t, ctx, client, sqlDB, uid, fmt.Sprintf("part-ref-1-%d", uid), deductKey, 2000, now)
		if bPerm, _ := client.UserPoint.Query().Where(userpoint.UserIDEQ(uid), userpoint.IDEQ(permID)).Only(ctx); bPerm.BalanceCenti != 1500 {
			t.Fatalf("after refund1 perm expected 1500, got %d", bPerm.BalanceCenti)
		}
		if bLate, _ := client.UserPoint.Query().Where(userpoint.UserIDEQ(uid), userpoint.IDEQ(lateID)).Only(ctx); bLate.BalanceCenti != 500 {
			t.Fatalf("after refund1 late expected 500, got %d", bLate.BalanceCenti)
		}

		// 第 2 次部分回退 25.00 -> 跳过已满永久，退满晚临时(+15.00) + 早临时(+10.00)，早临时恢复 Active 且不延过期时间
		enqueueAndExecuteRefund(t, ctx, client, sqlDB, uid, fmt.Sprintf("part-ref-2-%d", uid), deductKey, 2500, now.Add(time.Hour))
		if bLate, _ := client.UserPoint.Query().Where(userpoint.UserIDEQ(uid), userpoint.IDEQ(lateID)).Only(ctx); bLate.BalanceCenti != 2000 {
			t.Fatalf("after refund2 late expected 2000, got %d", bLate.BalanceCenti)
		}
		if bEarly, _ := client.UserPoint.Query().Where(userpoint.UserIDEQ(uid), userpoint.IDEQ(earlyID)).Only(ctx); bEarly.BalanceCenti != 1000 || bEarly.Status != sharedmodel.PointBucketStatusActive || !bEarly.ExpireAt.Equal(earlyExp) {
			t.Fatalf("after refund2 early mismatch: bal=%d status=%d exp=%v", bEarly.BalanceCenti, bEarly.Status, bEarly.ExpireAt)
		}

		// 第 3 次超退 0.01 -> ErrPointRefundExceeded
		err := runPointTx(ctx, client, func(tx *ent.Client) error {
			_, e := pointdata.NewUserPointOpProvider(tx).EnqueueRefundTx(ctx, pointdata.EnqueueRefundInput{
				UserID: uid, IdempotencyKey: fmt.Sprintf("part-ref-3-%d", uid), DeductIdempotencyKey: deductKey, PointsCenti: 1, Now: now,
			})
			return e
		})
		if !errors.Is(err, pointdata.ErrPointRefundExceeded) {
			t.Fatalf("expected ErrPointRefundExceeded, got %v", err)
		}
	})

	t.Run("06_Refund_To_ExpiredTempBucket_WithUncleanedResidual_CleanSplitLogs", func(t *testing.T) {
		uid := createTestPointUser(t, ctx, client, sqlDB)
		expAt := now.Add(2 * time.Hour)
		var bucketID int
		withPointTx(t, ctx, client, func(tx *ent.Client) error {
			var err error
			bucketID, _, err = pointdata.GrantDirectTx(ctx, tx, pointdata.DirectGrantInput{
				UserID: uid, PointType: 2, BizType: 3, PointsCenti: 10000, ExpireAt: &expAt, Now: now,
			})
			return err
		})
		deductKey := fmt.Sprintf("exp-deduct-%d", uid)
		enqueueAndExecuteDeduct(t, ctx, client, sqlDB, uid, deductKey, 4000, now) // 桶剩 60.00

		// 过期后（定时任务尚未跑）发起消费回退 +40.00：原 60.00 独立记自然过期，+40/-40 挂本次 refund op，最终余额 0 且 status=Expired
		afterExp := now.Add(3 * time.Hour)
		refOp := enqueueAndExecuteRefund(t, ctx, client, sqlDB, uid, fmt.Sprintf("exp-refund-%d", uid), deductKey, 4000, afterExp)
		b, _ := client.UserPoint.Query().Where(userpoint.UserIDEQ(uid), userpoint.IDEQ(bucketID)).Only(ctx)
		if b.BalanceCenti != 0 || b.Status != sharedmodel.PointBucketStatusExpired {
			t.Fatalf("expired bucket after refund should have 0 balance & Expired status, got bal=%d status=%d", b.BalanceCenti, b.Status)
		}
		expLogs, _, logErr := pointdata.NewUserPointLogProvider(client, sqlDB).WithLocation(loc).List(ctx, pointdata.LogListFilter{
			Year:    afterExp.In(loc).Year(),
			UserID:  uid,
			BizType: sharedmodel.PointBizExpire,
		})
		if logErr != nil || len(expLogs) != 2 {
			t.Fatalf("expected 2 separate expire logs (60.00 natural + 40.00 refund-expired), got %d err=%v", len(expLogs), logErr)
		}
		var sawNatural, sawRefundExp bool
		for _, l := range expLogs {
			if l.PointsCenti == 6000 && l.OpID == 0 {
				sawNatural = true
			}
			if l.PointsCenti == 4000 && l.OpID == refOp.ID {
				sawRefundExp = true
			}
		}
		if !sawNatural || !sawRefundExp {
			t.Fatalf("expected clean split expire logs (6000 op=0 & 4000 op=%d), got %+v", refOp.ID, expLogs)
		}
	})

	t.Run("07_OrderGrantIdempotency_PermanentRefundPriority_And_NonConsumeRefundGuard", func(t *testing.T) {
		uid := createTestPointUser(t, ctx, client, sqlDB)
		orderNo := fmt.Sprintf("ORD-PERM-%d", uid)
		actSetting := sharedmodel.PointsSetting{ActivityMaxPoints: 10000, ActivityExpireDays: 30}
		withPointTx(t, ctx, client, func(tx *ent.Client) error {
			// 用户原有 50.00 活动临时积分
			if _, _, err := pointdata.GrantDirectTx(ctx, tx, pointdata.DirectGrantInput{
				UserID: uid, PointType: 2, BizType: 4, PointsCenti: 5000, ActivitySetting: actSetting, Now: now,
			}); err != nil {
				return err
			}
			// 购买永久积分套餐 +100.00，并重放一次验证业务幂等不双发
			for i := 0; i < 2; i++ {
				if _, _, err := pointdata.GrantDirectTx(ctx, tx, pointdata.DirectGrantInput{
					UserID: uid, PointType: 1, BizType: 1, PointsCenti: 10000, SourceRef: orderNo,
					IdempotencyKey: "order_paid:" + orderNo, EnforceOpIdempotency: true, Now: now,
				}); err != nil {
					return err
				}
			}
			// 订单退款：必须优先扣回永久桶 100.00，保护用户原有 50.00 活动临时积分
			revoked, err := pointdata.RevokeByOrderRefundTx(ctx, tx, pointdata.OrderRefundRevokeInput{
				UserID: uid, OrderNo: orderNo, OriginPointType: 1, TargetCenti: 10000, Now: now,
			})
			if err != nil || revoked != 10000 {
				return fmt.Errorf("expected revoked=10000, got %d err=%v", revoked, err)
			}
			return nil
		})
		sum, _ := pointdata.NewUserPointProvider(client).GetSummary(ctx, uid, now)
		if sum.PermanentCenti != 0 || sum.ActivityCenti != 5000 {
			t.Fatalf("expected perm=0 & activity=5000 intact, got %+v", sum)
		}
		// 严禁把 order_refund:<orderNo> 当作消费单拿去调消费回退
		err := runPointTx(ctx, client, func(tx *ent.Client) error {
			_, e := pointdata.NewUserPointOpProvider(tx).EnqueueRefundTx(ctx, pointdata.EnqueueRefundInput{
				UserID: uid, IdempotencyKey: fmt.Sprintf("abuse-%d", uid), DeductIdempotencyKey: "order_refund:" + orderNo, PointsCenti: 1000, Now: now,
			})
			return e
		})
		if !errors.Is(err, pointdata.ErrPointOpNotRefundable) {
			t.Fatalf("expected ErrPointOpNotRefundable on order_refund key, got %v", err)
		}
	})

	t.Run("08_OrderUnfulfilledRefundNoop_And_OutOfOrderPaidBlocked", func(t *testing.T) {
		uid := createTestPointUser(t, ctx, client, sqlDB)
		orderNo := fmt.Sprintf("ORD-OOO-%d", uid)
		withPointTx(t, ctx, client, func(tx *ent.Client) error {
			if _, _, err := pointdata.GrantDirectTx(ctx, tx, pointdata.DirectGrantInput{
				UserID: uid, PointType: 1, BizType: 3, PointsCenti: 20000, Now: now,
			}); err != nil {
				return err
			}
			// 退款先到（尚未发分）：绝不误扣用户自有 200.00
			revoked, err := pointdata.RevokeByOrderRefundTx(ctx, tx, pointdata.OrderRefundRevokeInput{
				UserID: uid, OrderNo: orderNo, OriginPointType: 1, TargetCenti: 10000, Now: now,
			})
			if err != nil || revoked != 0 {
				return fmt.Errorf("unfulfilled order refund should revoke 0, got %d err=%v", revoked, err)
			}
			// 迟到的支付发分消息到达：被占位凭证拦截，不补发
			_, actual, err := pointdata.GrantDirectTx(ctx, tx, pointdata.DirectGrantInput{
				UserID: uid, PointType: 1, BizType: 1, PointsCenti: 10000, SourceRef: orderNo,
				IdempotencyKey: "order_paid:" + orderNo, EnforceOpIdempotency: true, Now: now.Add(time.Minute),
			})
			if err != nil || actual != 0 {
				return fmt.Errorf("late paid after refund should grant 0, got %d err=%v", actual, err)
			}
			return nil
		})
		sum, _ := pointdata.NewUserPointProvider(client).GetSummary(ctx, uid, now)
		if sum.PermanentCenti != 20000 {
			t.Fatalf("expected user own 20000 completely untouched, got %+v", sum)
		}
	})

	t.Run("09_OrderTempExpiredAfterPartialUse_RefundConservation_NoDoubleDeduct", func(t *testing.T) {
		uid := createTestPointUser(t, ctx, client, sqlDB)
		orderNo := fmt.Sprintf("ORD-EXP-%d", uid)
		expAt := now.AddDate(0, 0, 7)
		withPointTx(t, ctx, client, func(tx *ent.Client) error {
			if _, _, err := pointdata.GrantDirectTx(ctx, tx, pointdata.DirectGrantInput{
				UserID: uid, PointType: 1, BizType: 3, PointsCenti: 20000, Now: now,
			}); err != nil {
				return err
			}
			_, _, err := pointdata.GrantDirectTx(ctx, tx, pointdata.DirectGrantInput{
				UserID: uid, PointType: 2, BizType: 1, PointsCenti: 10000, ExpireAt: &expAt, SourceRef: orderNo,
				IdempotencyKey: "order_paid:" + orderNo, EnforceOpIdempotency: true, Now: now,
			})
			return err
		})
		// 用户消费 60.00（临时桶剩 40.00）
		enqueueAndExecuteDeduct(t, ctx, client, sqlDB, uid, fmt.Sprintf("ord-exp-use-%d", uid), 6000, now.Add(time.Hour))
		// Day 9 临时桶已过期（剩余 40.00 自然失效），此时后台退款该订单：只能补扣实际净消费的 60.00，用户永久余额须为 140.00
		day9 := now.AddDate(0, 0, 9)
		withPointTx(t, ctx, client, func(tx *ent.Client) error {
			revoked, err := pointdata.RevokeByOrderRefundTx(ctx, tx, pointdata.OrderRefundRevokeInput{
				UserID: uid, OrderNo: orderNo, OriginPointType: 2, TargetCenti: 10000, SQLDB: sqlDB, Now: day9,
			})
			if err != nil || revoked != 6000 {
				return fmt.Errorf("expected net revoked=6000 (10000-4000 expired), got %d err=%v", revoked, err)
			}
			return nil
		})
		sum, _ := pointdata.NewUserPointProvider(client).GetSummary(ctx, uid, day9)
		if sum.PermanentCenti != 14000 || sum.AvailableCenti != 14000 {
			t.Fatalf("expected strict conservation permanent=14000, got %+v", sum)
		}
	})

	t.Run("10_ArbitrageClawback_BuyConsumeZero_OrderRefundShortfall_ThenConsumeRefund", func(t *testing.T) {
		uid := createTestPointUser(t, ctx, client, sqlDB)
		orderNo := fmt.Sprintf("ORD-ARB-%d", uid)
		expAt := now.AddDate(0, 0, 30)
		withPointTx(t, ctx, client, func(tx *ent.Client) error {
			_, _, err := pointdata.GrantDirectTx(ctx, tx, pointdata.DirectGrantInput{
				UserID: uid, PointType: 2, BizType: 1, PointsCenti: 10000, ExpireAt: &expAt, SourceRef: orderNo,
				IdempotencyKey: "order_paid:" + orderNo, EnforceOpIdempotency: true, Now: now,
			})
			return err
		})
		// 1. 消费扣光 100.00（余 0）
		deductKey := fmt.Sprintf("arb-deduct-%d", uid)
		enqueueAndExecuteDeduct(t, ctx, client, sqlDB, uid, deductKey, 10000, now)
		// 2. 订单退款（因余额为 0，记欠额 points=10000, actual=0）
		withPointTx(t, ctx, client, func(tx *ent.Client) error {
			revoked, err := pointdata.RevokeByOrderRefundTx(ctx, tx, pointdata.OrderRefundRevokeInput{
				UserID: uid, OrderNo: orderNo, OriginPointType: 2, TargetCenti: 10000, SQLDB: sqlDB, Now: now.Add(time.Minute),
			})
			if err != nil || revoked != 0 {
				return fmt.Errorf("expected revoked=0 when balance is 0, got %d err=%v", revoked, err)
			}
			return nil
		})
		// 3. 随后取消消费回退 +100.00：同事务必须自动冲抵历史退单欠额 -100.00，最终余额严格归 0
		enqueueAndExecuteRefund(t, ctx, client, sqlDB, uid, fmt.Sprintf("arb-refund-%d", uid), deductKey, 10000, now.Add(2*time.Minute))
		sum, _ := pointdata.NewUserPointProvider(client).GetSummary(ctx, uid, now.Add(2*time.Minute))
		if sum.AvailableCenti != 0 {
			t.Fatalf("arbitrage loophole! expected 0 available balance after clawback, got %+v", sum)
		}
		refundOp, err := pointdata.NewUserPointOpProvider(client).GetByIdempotencyKey(ctx, "order_refund:"+orderNo)
		if err != nil || refundOp.ActualCenti != 10000 {
			t.Fatalf("expected order_refund op shortfall settled to actual=10000, got %+v err=%v", refundOp, err)
		}
	})

	t.Run("11_DailyExpireDueBucketsBatch_SkipLocked_And_AffectedUsers", func(t *testing.T) {
		uid := createTestPointUser(t, ctx, client, sqlDB)
		pastExp := now.Add(-time.Minute)
		futureExp := now.AddDate(0, 0, 10)
		withPointTx(t, ctx, client, func(tx *ent.Client) error {
			if _, _, err := pointdata.GrantDirectTx(ctx, tx, pointdata.DirectGrantInput{
				UserID: uid, PointType: 2, BizType: 3, PointsCenti: 1200, ExpireAt: &pastExp, Now: now,
			}); err != nil {
				return err
			}
			_, _, err := pointdata.GrantDirectTx(ctx, tx, pointdata.DirectGrantInput{
				UserID: uid, PointType: 2, BizType: 3, PointsCenti: 3400, ExpireAt: &futureExp, Now: now,
			})
			return err
		})
		var affected int64
		var users []int
		withPointTx(t, ctx, client, func(tx *ent.Client) error {
			var err error
			affected, users, err = pointdata.NewUserPointProvider(tx, sqlDB).ExpireDueBucketsBatch(ctx, now, 200)
			return err
		})
		if affected < 1 || len(users) < 1 {
			t.Fatalf("expected at least 1 expired bucket & affected user, got affected=%d users=%v", affected, users)
		}
		sum, _ := pointdata.NewUserPointProvider(client).GetSummary(ctx, uid, now)
		if sum.AvailableCenti != 3400 {
			t.Fatalf("expected future bucket 3400 intact, got %+v", sum)
		}
	})

	t.Run("12_TableWideUniqueIdempotencyKey_CrossOpType_And_ParamConflict", func(t *testing.T) {
		uid := createTestPointUser(t, ctx, client, sqlDB)
		withPointTx(t, ctx, client, func(tx *ent.Client) error {
			_, _, err := pointdata.GrantDirectTx(ctx, tx, pointdata.DirectGrantInput{
				UserID: uid, PointType: 1, BizType: 3, PointsCenti: 5000, Now: now,
			})
			return err
		})
		key := fmt.Sprintf("global-uniq-%d", uid)
		enqueueAndExecuteDeduct(t, ctx, client, sqlDB, uid, key, 1000, now)

		// 1. 同用户同操作同金额重试：幂等返回 Duplicate=true
		var dupRes pointdata.EnqueueResult
		withPointTx(t, ctx, client, func(tx *ent.Client) error {
			var err error
			dupRes, err = pointdata.NewUserPointOpProvider(tx).EnqueueDeductTx(ctx, pointdata.EnqueueDeductInput{
				UserID: uid, IdempotencyKey: key, PointsCenti: 1000, Now: now,
			})
			return err
		})
		if !dupRes.Duplicate || dupRes.Op == nil || dupRes.Op.IdempotencyKey != key {
			t.Fatalf("expected idempotent duplicate hit, got %+v", dupRes)
		}

		// 2. 同 key 传不同扣减金额 -> ErrPointIdempotencyConflict
		errDiffAmt := runPointTx(ctx, client, func(tx *ent.Client) error {
			_, e := pointdata.NewUserPointOpProvider(tx).EnqueueDeductTx(ctx, pointdata.EnqueueDeductInput{
				UserID: uid, IdempotencyKey: key, PointsCenti: 2000, Now: now,
			})
			return e
		})
		if !errors.Is(errDiffAmt, pointdata.ErrPointIdempotencyConflict) {
			t.Fatalf("expected ErrPointIdempotencyConflict for different deduct amount, got %v", errDiffAmt)
		}

		// 3. 同 key 跨操作类型用于 Grant 或 Refund -> ErrPointIdempotencyConflict
		errCrossGrant := runPointTx(ctx, client, func(tx *ent.Client) error {
			_, e := pointdata.NewUserPointOpProvider(tx).EnqueueGrantTx(ctx, pointdata.EnqueueGrantInput{
				UserID: uid, IdempotencyKey: key, PointType: 1, BizType: 3, PointsCenti: 1000, Now: now,
			})
			return e
		})
		if !errors.Is(errCrossGrant, pointdata.ErrPointIdempotencyConflict) {
			t.Fatalf("expected ErrPointIdempotencyConflict for cross-type grant reuse, got %v", errCrossGrant)
		}
		errCrossRefund := runPointTx(ctx, client, func(tx *ent.Client) error {
			_, e := pointdata.NewUserPointOpProvider(tx).EnqueueRefundTx(ctx, pointdata.EnqueueRefundInput{
				UserID: uid, IdempotencyKey: key, DeductIdempotencyKey: key, PointsCenti: 1000, Now: now,
			})
			return e
		})
		if !errors.Is(errCrossRefund, pointdata.ErrPointIdempotencyConflict) {
			t.Fatalf("expected ErrPointIdempotencyConflict for cross-type refund reuse, got %v", errCrossRefund)
		}

		// 4. 仅凭 idempotencyKey 单键即可唯一定位原操作单
		found, err := pointdata.NewUserPointOpProvider(client).GetByIdempotencyKey(ctx, key)
		if err != nil || found.OpType != sharedmodel.PointOpTypeDeduct || found.PointsCenti != 1000 {
			t.Fatalf("single-key lookup failed: op=%+v err=%v", found, err)
		}
	})

	t.Run("13_AdminDeductStrictAndAllowPartial_And_BucketPagination", func(t *testing.T) {
		uid := createTestPointUser(t, ctx, client, sqlDB)
		expSoon := now.AddDate(0, 0, 5)
		withPointTx(t, ctx, client, func(tx *ent.Client) error {
			if _, _, err := pointdata.GrantDirectTx(ctx, tx, pointdata.DirectGrantInput{
				UserID: uid, PointType: 1, BizType: 3, PointsCenti: 5000, SQLDB: sqlDB, Now: now,
			}); err != nil {
				return err
			}
			_, _, err := pointdata.GrantDirectTx(ctx, tx, pointdata.DirectGrantInput{
				UserID: uid, PointType: 2, BizType: 3, PointsCenti: 3000, ExpireAt: &expSoon, SQLDB: sqlDB, Now: now,
			})
			return err
		})
		// 严格模式超额核减应报错拦截
		errStrict := runPointTx(ctx, client, func(tx *ent.Client) error {
			_, e := pointdata.AdminDeductDirectTx(ctx, tx, pointdata.AdminDeductInput{
				UserID: uid, PointsCenti: 10000, AllowPartial: false, Remark: "strict check", OperatorAdminID: 1, SQLDB: sqlDB, Now: now,
			})
			return e
		})
		if !errors.Is(errStrict, pointdata.ErrInsufficientPoints) {
			t.Fatalf("expected ErrInsufficientPoints for strict admin deduct, got %v", errStrict)
		}
		// 开启 allowPartial 应扣尽剩余 80.00 至 0，绝不负余额
		var partialRes pointdata.AdminDeductResult
		withPointTx(t, ctx, client, func(tx *ent.Client) error {
			var err error
			partialRes, err = pointdata.AdminDeductDirectTx(ctx, tx, pointdata.AdminDeductInput{
				UserID: uid, PointsCenti: 10000, AllowPartial: true, Remark: "partial clawback", OperatorAdminID: 1, SQLDB: sqlDB, Now: now,
			})
			return err
		})
		if partialRes.ActualCenti != 8000 {
			t.Fatalf("expected partial admin deduct actual=8000, got %d", partialRes.ActualCenti)
		}
		sum, _ := pointdata.NewUserPointProvider(client, sqlDB).GetSummary(ctx, uid, now)
		if sum.AvailableCenti != 0 {
			t.Fatalf("expected 0 available after partial deduct, got %+v", sum)
		}
		// 分页批次查询：includeInactive=false 返回 0，includeInactive=true 返回 2 条且分页准确
		activeList, activeTotal, err := pointdata.NewUserPointProvider(client, sqlDB).ListBucketsPaged(ctx, uid, false, 1, 1)
		if err != nil || activeTotal != 0 || len(activeList) != 0 {
			t.Fatalf("expected 0 active buckets, got total=%d len=%d err=%v", activeTotal, len(activeList), err)
		}
		allList, allTotal, err := pointdata.NewUserPointProvider(client, sqlDB).ListBucketsPaged(ctx, uid, true, 1, 1)
		if err != nil || allTotal != 2 || len(allList) != 1 {
			t.Fatalf("expected paged inactive buckets total=2 pageSize=1, got total=%d len=%d err=%v", allTotal, len(allList), err)
		}
	})

	t.Run("14_TwoPhaseFreeze_PartialSettle_RefundSettled_And_ExpiredUnfreeze", func(t *testing.T) {
		uid := createTestPointUser(t, ctx, client, sqlDB)
		expSoon := now.Add(2 * time.Hour)
		withPointTx(t, ctx, client, func(tx *ent.Client) error {
			if _, _, err := pointdata.GrantDirectTx(ctx, tx, pointdata.DirectGrantInput{
				UserID: uid, PointType: 2, BizType: 3, PointsCenti: 4000, ExpireAt: &expSoon, SQLDB: sqlDB, Now: now,
			}); err != nil {
				return err
			}
			_, _, err := pointdata.GrantDirectTx(ctx, tx, pointdata.DirectGrantInput{
				UserID: uid, PointType: 1, BizType: 3, PointsCenti: 6000, SQLDB: sqlDB, Now: now,
			})
			return err
		})
		// 1. 预冻结 50.00（FEFO 冻结临时 40.00 + 永久 10.00），不产生消费流水
		freezeKey := fmt.Sprintf("frz-%d", uid)
		withPointTx(t, ctx, client, func(tx *ent.Client) error {
			res, err := pointdata.FreezeTx(ctx, tx, pointdata.FreezeInput{
				UserID: uid, IdempotencyKey: freezeKey, PointsCenti: 5000, Scene: "ai_task", SQLDB: sqlDB, Now: now,
			})
			if err != nil || res.AvailableAfterCenti != 5000 || res.FrozenAfterCenti != 5000 {
				return fmt.Errorf("unexpected freeze result: %+v err=%v", res, err)
			}
			return nil
		})
		// 2. 实际仅消耗 45.50 结算：正序实扣临时 40.00 + 永久 5.50，剩余 4.50 永久自动解冻回可用（永久剩 54.50）
		settleKey := fmt.Sprintf("stl-%d", uid)
		withPointTx(t, ctx, client, func(tx *ent.Client) error {
			res, err := pointdata.SettleFreezeTx(ctx, tx, pointdata.SettleFreezeInput{
				UserID: uid, IdempotencyKey: settleKey, FreezeIdempotencyKey: freezeKey, PointsCenti: 4550, SQLDB: sqlDB, Now: now.Add(time.Minute),
			})
			if err != nil || res.AvailableAfterCenti != 5450 || res.FrozenAfterCenti != 0 {
				return fmt.Errorf("unexpected settle result: %+v err=%v", res, err)
			}
			return nil
		})
		// 3. 结算生成的实扣单可直接走 /points/refund 原路回退 5.50（逆序退回永久 5.50，永久恢复 60.00）
		enqueueAndExecuteRefund(t, ctx, client, sqlDB, uid, fmt.Sprintf("ref-stl-%d", uid), settleKey, 550, now.Add(2*time.Minute))
		sum, _ := pointdata.NewUserPointProvider(client, sqlDB).GetSummary(ctx, uid, now.Add(2*time.Minute))
		if sum.PermanentCenti != 6000 || sum.AvailableCenti != 6000 {
			t.Fatalf("expected perm=6000 after refunding settled freeze, got %+v", sum)
		}
		// 4. 冻结期间临时桶过期再解冻：绝不复活过期临时积分
		expShort := now.Add(3 * time.Minute)
		withPointTx(t, ctx, client, func(tx *ent.Client) error {
			_, _, err := pointdata.GrantDirectTx(ctx, tx, pointdata.DirectGrantInput{
				UserID: uid, PointType: 2, BizType: 3, PointsCenti: 2000, ExpireAt: &expShort, SQLDB: sqlDB, Now: now.Add(2 * time.Minute),
			})
			return err
		})
		frz2Key := fmt.Sprintf("frz2-%d", uid)
		withPointTx(t, ctx, client, func(tx *ent.Client) error {
			_, err := pointdata.FreezeTx(ctx, tx, pointdata.FreezeInput{
				UserID: uid, IdempotencyKey: frz2Key, PointsCenti: 2000, SQLDB: sqlDB, Now: now.Add(2*time.Minute + 30*time.Second),
			})
			return err
		})
		withPointTx(t, ctx, client, func(tx *ent.Client) error {
			_, err := pointdata.UnfreezeTx(ctx, tx, pointdata.UnfreezeInput{
				UserID: uid, IdempotencyKey: fmt.Sprintf("unfrz2-%d", uid), FreezeIdempotencyKey: frz2Key, Remark: "cancel", SQLDB: sqlDB, Now: now.Add(10 * time.Minute),
			})
			return err
		})
		sumAfterExpUnfreeze, _ := pointdata.NewUserPointProvider(client, sqlDB).GetSummary(ctx, uid, now.Add(10*time.Minute))
		if sumAfterExpUnfreeze.TemporaryCenti != 0 || sumAfterExpUnfreeze.PermanentCenti != 6000 || sumAfterExpUnfreeze.FrozenCenti != 0 {
			t.Fatalf("expired temp freeze should not revive on unfreeze, got %+v", sumAfterExpUnfreeze)
		}
	})

	t.Run("15_OrderRefundCrossBucketPermanentSwapRestoration", func(t *testing.T) {
		uid := createTestPointUser(t, ctx, client, sqlDB)
		orderNo := fmt.Sprintf("ORD-SWAP-%d", uid)
		expAt := now.AddDate(0, 0, 7)
		withPointTx(t, ctx, client, func(tx *ent.Client) error {
			// 自有永久 100.00 + 订单临时 50.00
			if _, _, err := pointdata.GrantDirectTx(ctx, tx, pointdata.DirectGrantInput{
				UserID: uid, PointType: 1, BizType: 3, PointsCenti: 10000, SQLDB: sqlDB, Now: now,
			}); err != nil {
				return err
			}
			_, _, err := pointdata.GrantDirectTx(ctx, tx, pointdata.DirectGrantInput{
				UserID: uid, PointType: 2, BizType: 1, PointsCenti: 5000, ExpireAt: &expAt, SourceRef: orderNo,
				IdempotencyKey: "order_paid:" + orderNo, EnforceOpIdempotency: true, SQLDB: sqlDB, Now: now,
			})
			return err
		})
		// 1. 消费 30.00（从订单临时桶扣，临时剩 20.00，永久 100.00）
		deductKey := fmt.Sprintf("swap-use-%d", uid)
		enqueueAndExecuteDeduct(t, ctx, client, sqlDB, uid, deductKey, 3000, now.Add(time.Hour))
		// 2. 订单退款回收 50.00：扣完临时 20.00 + 跨桶垫扣永久 30.00（永久剩 70.00，swap_perm_pending_centi=3000）
		withPointTx(t, ctx, client, func(tx *ent.Client) error {
			revoked, err := pointdata.RevokeByOrderRefundTx(ctx, tx, pointdata.OrderRefundRevokeInput{
				UserID: uid, OrderNo: orderNo, OriginPointType: 2, TargetCenti: 5000, SQLDB: sqlDB, Now: now.Add(2 * time.Hour),
			})
			if err != nil || revoked != 5000 {
				return fmt.Errorf("expected revoked=5000, got %d err=%v", revoked, err)
			}
			return nil
		})
		// 3. 哪怕过了临时桶有效期（Day 10），原消费取消回退 30.00 仍必须精准置换归还到用户唯一永久桶（恢复 100.00 永久）
		enqueueAndExecuteRefund(t, ctx, client, sqlDB, uid, fmt.Sprintf("swap-ref-%d", uid), deductKey, 3000, now.AddDate(0, 0, 10))
		sum, _ := pointdata.NewUserPointProvider(client, sqlDB).GetSummary(ctx, uid, now.AddDate(0, 0, 10))
		if sum.PermanentCenti != 10000 || sum.TemporaryCenti != 0 {
			t.Fatalf("expected 10000 permanent restored via swap, got %+v", sum)
		}
	})

	t.Run("16_CrossYearSegmentedLogPagination", func(t *testing.T) {
		uid := createTestPointUser(t, ctx, client, sqlDB)
		currYear := now.In(loc).Year()
		prevYear := currYear - 1
		t.Cleanup(func() {
			_, _ = sqlDB.ExecContext(ctx, fmt.Sprintf(`DELETE FROM "user_point_logs_%04d" WHERE user_id = $1`, prevYear), uid)
		})
		logs := pointdata.NewUserPointLogProvider(client, sqlDB).WithLocation(loc)
		prevTime := time.Date(prevYear, 12, 31, 23, 0, 0, 0, loc)
		currTime := time.Date(currYear, 1, 1, 1, 0, 0, 0, loc)
		for i := 0; i < 2; i++ {
			if err := logs.Append(ctx, pointdata.LogCreateInput{
				UserID: uid, BucketID: 1, PointType: 1, BizType: 3, Direction: 1, PointsCenti: 100, BucketBalanceAfterCenti: 100, CreatedAt: prevTime.Add(time.Duration(i) * time.Minute),
			}); err != nil {
				t.Fatalf("append prev year log: %v", err)
			}
		}
		if err := logs.Append(ctx, pointdata.LogCreateInput{
			UserID: uid, BucketID: 1, PointType: 1, BizType: 3, Direction: 1, PointsCenti: 200, BucketBalanceAfterCenti: 300, CreatedAt: currTime,
		}); err != nil {
			t.Fatalf("append curr year log: %v", err)
		}
		page1, err := logs.ListCrossYear(ctx, pointdata.LogListFilter{UserID: uid, Page: 1, PageSize: 2})
		if err != nil || page1.Total != 3 || len(page1.Items) != 2 || !page1.PrevYearAvailable {
			t.Fatalf("cross-year page1 mismatch: %+v err=%v", page1, err)
		}
		if page1.Items[0].Year != currYear || page1.Items[1].Year != prevYear {
			t.Fatalf("expected [currYear, prevYear] on boundary page, got [%d, %d]", page1.Items[0].Year, page1.Items[1].Year)
		}
		page2, err := logs.ListCrossYear(ctx, pointdata.LogListFilter{UserID: uid, Page: 2, PageSize: 2})
		if err != nil || len(page2.Items) != 1 || page2.Items[0].Year != prevYear {
			t.Fatalf("cross-year page2 mismatch: %+v err=%v", page2, err)
		}
	})

	t.Run("17_UserCancelSettlesPointsAndWritesSnapshot", func(t *testing.T) {
		uid := createTestPointUser(t, ctx, client, sqlDB)
		withPointTx(t, ctx, client, func(tx *ent.Client) error {
			_, _, err := pointdata.GrantDirectTx(ctx, tx, pointdata.DirectGrantInput{
				UserID: uid, PointType: 1, BizType: 3, PointsCenti: 7500, SQLDB: sqlDB, Now: now,
			})
			return err
		})
		var snap pointdata.UserCancelPointsSnapshot
		withPointTx(t, ctx, client, func(tx *ent.Client) error {
			var err error
			snap, err = pointdata.SettleUserCancellationTx(ctx, tx, pointdata.UserCancelPointsInput{
				UserID: uid, OperatorType: sharedmodel.PointOperatorAdmin, OperatorID: 1, Reason: "user_request", SQLDB: sqlDB, Now: now,
			})
			return err
		})
		if snap.AvailableCenti != 7500 || snap.ClearedCenti != 7500 {
			t.Fatalf("expected cancel snapshot cleared=7500, got %+v", snap)
		}
		sum, _ := pointdata.NewUserPointProvider(client, sqlDB).GetSummary(ctx, uid, now)
		if sum.AvailableCenti != 0 {
			t.Fatalf("expected 0 points after cancel, got %+v", sum)
		}
	})

	t.Run("18_Purge180DaysHistoryAndTimeoutFreezeRelease", func(t *testing.T) {
		uid := createTestPointUser(t, ctx, client, sqlDB)
		oldTime := now.AddDate(0, 0, -200)
		oldExp := oldTime.AddDate(0, 0, 7)
		withPointTx(t, ctx, client, func(tx *ent.Client) error {
			if _, _, err := pointdata.GrantDirectTx(ctx, tx, pointdata.DirectGrantInput{
				UserID: uid, PointType: 1, BizType: 3, PointsCenti: 5000, SQLDB: sqlDB, Now: oldTime,
			}); err != nil {
				return err
			}
			// 创建 1 条超 180 天已耗尽普通临时死批次
			if _, err := tx.UserPoint.Create().
				SetUserID(uid).SetPointType(2).SetBizType(3).SetTotalCenti(1000).SetBalanceCenti(0).
				SetExpireAt(oldExp).SetStatus(sharedmodel.PointBucketStatusExhausted).
				SetCreatedAt(oldTime).SetUpdatedAt(oldTime).Save(ctx); err != nil {
				return err
			}
			// 创建 1 条超 180 天终态操作单
			if _, err := tx.UserPointOp.Create().
				SetOpNo(fmt.Sprintf("PTOLD%d", uid)).SetUserID(uid).SetOpType(1).SetBizType(5).
				SetIdempotencyKey(fmt.Sprintf("old-op-%d", uid)).SetPointsCenti(500).SetActualCenti(500).
				SetStatus(sharedmodel.PointOpStatusSucceeded).SetCreatedAt(oldTime).SetCompletedAt(oldTime).Save(ctx); err != nil {
				return err
			}
			// 创建 1 条超 24h 未结算僵尸冻结单
			_, err := pointdata.FreezeTx(ctx, tx, pointdata.FreezeInput{
				UserID: uid, IdempotencyKey: fmt.Sprintf("zombie-frz-%d", uid), PointsCenti: 1000, SQLDB: sqlDB, Now: now.Add(-30 * time.Hour),
			})
			return err
		})
		// 1. 僵尸冻结超时释放
		var released int64
		withPointTx(t, ctx, client, func(tx *ent.Client) error {
			var err error
			released, _, err = pointdata.ReleaseExpiredFreezesBatch(ctx, tx, sqlDB, now.Add(-24*time.Hour), now, 50)
			return err
		})
		if released < 1 {
			t.Fatalf("expected at least 1 zombie freeze released, got %d", released)
		}
		// 2. 180 天历史终态单与死批次清理（永久主行绝不被删）
		cutoff := now.AddDate(0, 0, -180)
		delOps, err := pointdata.PurgeExpiredOpsBatch(ctx, sqlDB, cutoff, 50)
		if err != nil || delOps < 1 {
			t.Fatalf("expected expired ops purged >= 1, got %d err=%v", delOps, err)
		}
		delBuckets, err := pointdata.PurgeInactiveTempBucketsBatch(ctx, sqlDB, cutoff, 50)
		if err != nil || delBuckets < 1 {
			t.Fatalf("expected inactive temp buckets purged >= 1, got %d err=%v", delBuckets, err)
		}
		sum, _ := pointdata.NewUserPointProvider(client, sqlDB).GetSummary(ctx, uid, now)
		if sum.PermanentCenti != 5000 || sum.FrozenCenti != 0 {
			t.Fatalf("permanent bucket must remain intact and frozen=0, got %+v", sum)
		}
	})
}

func createTestPointUser(t *testing.T, ctx context.Context, client *ent.Client, sqlDB *stdsql.DB) int {
	t.Helper()
	uname := fmt.Sprintf("pt_it_%d", time.Now().UnixNano())
	u, err := client.User.Create().SetUsername(uname).SetNickname("Points Test").Save(ctx)
	if err != nil {
		t.Fatalf("create test user: %v", err)
	}
	t.Cleanup(func() {
		yr := time.Now().Year()
		for _, y := range []int{yr, yr + 1} {
			_, _ = sqlDB.ExecContext(ctx, fmt.Sprintf(`DELETE FROM "user_point_logs_%04d" WHERE user_id = $1`, y), u.ID)
		}
		_, _ = client.UserPointOp.Delete().Where(userpointop.UserIDEQ(u.ID)).Exec(ctx)
		_, _ = client.UserPoint.Delete().Where(userpoint.UserIDEQ(u.ID)).Exec(ctx)
		_, _ = sqlDB.ExecContext(ctx, `DELETE FROM users WHERE id = $1`, u.ID)
	})
	return u.ID
}

func runPointTx(ctx context.Context, client *ent.Client, fn func(*ent.Client) error) error {
	tx, err := client.Tx(ctx)
	if err != nil {
		return err
	}
	if err := fn(tx.Client()); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

func withPointTx(t *testing.T, ctx context.Context, client *ent.Client, fn func(*ent.Client) error) {
	t.Helper()
	if err := runPointTx(ctx, client, fn); err != nil {
		t.Fatalf("point tx failed: %v", err)
	}
}

func enqueueAndExecuteDeduct(t *testing.T, ctx context.Context, client *ent.Client, sqlDB *stdsql.DB, uid int, key string, centi int64, now time.Time) *ent.UserPointOp {
	t.Helper()
	var opID int
	withPointTx(t, ctx, client, func(tx *ent.Client) error {
		res, err := pointdata.NewUserPointOpProvider(tx).EnqueueDeductTx(ctx, pointdata.EnqueueDeductInput{
			UserID: uid, IdempotencyKey: key, PointsCenti: centi, Scene: "it_consume", Now: now,
		})
		if err != nil {
			return err
		}
		opID = res.Op.ID
		return nil
	})
	var execRes pointdata.ExecuteResult
	withPointTx(t, ctx, client, func(tx *ent.Client) error {
		var err error
		execRes, err = pointdata.ExecuteOpTx(ctx, tx, sqlDB, opID, nil, now)
		return err
	})
	return execRes.Op
}

func enqueueAndExecuteRefund(t *testing.T, ctx context.Context, client *ent.Client, sqlDB *stdsql.DB, uid int, key, deductKey string, centi int64, now time.Time) *ent.UserPointOp {
	t.Helper()
	var opID int
	withPointTx(t, ctx, client, func(tx *ent.Client) error {
		res, err := pointdata.NewUserPointOpProvider(tx).EnqueueRefundTx(ctx, pointdata.EnqueueRefundInput{
			UserID: uid, IdempotencyKey: key, DeductIdempotencyKey: deductKey, PointsCenti: centi, Now: now,
		})
		if err != nil {
			return err
		}
		opID = res.Op.ID
		return nil
	})
	var execRes pointdata.ExecuteResult
	withPointTx(t, ctx, client, func(tx *ent.Client) error {
		var err error
		execRes, err = pointdata.ExecuteOpTx(ctx, tx, sqlDB, opID, nil, now)
		return err
	})
	return execRes.Op
}
