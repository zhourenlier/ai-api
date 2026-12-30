-- 会员积分模块 P0 + P1 + P2 增强增量迁移（MEMBER-POINTS-001）：
-- 1. user_points：新增 frozen_centi（桶级两阶段预冻结占用）与 180 天死批次定时清理部分索引
-- 2. user_point_ops：新增 swap_perm_pending_centi（订单退款跨桶垫扣永久分待置换额），放宽 settle=0 检查约束，新增查询与 180 天清理索引

-- ============================================================
-- 1. user_points 增量列与约束（自动传播至全部 20 个 Hash 分区）
-- ============================================================
ALTER TABLE "user_points"
  ADD COLUMN "frozen_centi" bigint NOT NULL DEFAULT 0;

ALTER TABLE "user_points"
  ADD CONSTRAINT "chk_user_points_frozen_bounds"
  CHECK ("frozen_centi" >= 0 AND "frozen_centi" <= "balance_centi");

CREATE INDEX "idx_user_points_purge_inactive"
  ON "user_points" ("updated_at")
  WHERE ("point_type" = 2 AND "biz_type" <> 4 AND "status" IN (2, 3) AND "balance_centi" = 0 AND "frozen_centi" = 0);

-- ============================================================
-- 2. user_point_ops 增量列、约束放宽与查询/清理索引
-- ============================================================
ALTER TABLE "user_point_ops"
  ADD COLUMN "swap_perm_pending_centi" bigint NOT NULL DEFAULT 0;

ALTER TABLE "user_point_ops"
  ADD CONSTRAINT "chk_user_point_ops_swap_perm_nonneg"
  CHECK ("swap_perm_pending_centi" >= 0);

ALTER TABLE "user_point_ops"
  DROP CONSTRAINT IF EXISTS "chk_user_point_ops_points_pos";

ALTER TABLE "user_point_ops"
  ADD CONSTRAINT "chk_user_point_ops_points_pos"
  CHECK (("op_type" = 5 AND "points_centi" >= 0) OR "points_centi" > 0);

CREATE INDEX "idx_user_point_ops_user_id_desc"
  ON "user_point_ops" ("user_id", "id" DESC);

CREATE INDEX "idx_user_point_ops_status_completed_at"
  ON "user_point_ops" ("status", "completed_at");
