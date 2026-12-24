package product

import (
	"context"
	stdsql "database/sql"
	"errors"
	"fmt"
	"strings"
)

// preMigrateProductSchema 在 Ent 自动迁移前执行幂等预迁移（包含 stat_date 转 DATE、users.status 转 smallint 与清理废弃列）。
func preMigrateProductSchema(ctx context.Context, db *stdsql.DB) error {
	if db == nil {
		return nil
	}
	if err := preMigrateStatDateToDate(ctx, db); err != nil {
		return err
	}
	if err := preMigrateUserStatusToSmallint(ctx, db); err != nil {
		return err
	}
	return preDropUserOAuthBindingAvatar(ctx, db)
}

// preDropUserOAuthBindingAvatar 幂等清理存量产品库 user_oauth_bindings 表已废弃的 avatar 列。
func preDropUserOAuthBindingAvatar(ctx context.Context, db *stdsql.DB) error {
	hasCol, err := tableHasColumn(ctx, db, "user_oauth_bindings", "avatar")
	if err != nil || !hasCol {
		return err
	}
	if _, err := db.ExecContext(ctx, `ALTER TABLE user_oauth_bindings DROP COLUMN IF EXISTS avatar`); err != nil {
		return fmt.Errorf("drop user_oauth_bindings.avatar: %w", err)
	}
	return nil
}

// preMigrateStatDateToDate 将存量 source_daily_stats.stat_date 从字符串幂等转为 PostgreSQL DATE。
func preMigrateStatDateToDate(ctx context.Context, db *stdsql.DB) error {
	var dataType string
	err := db.QueryRowContext(
		ctx,
		`SELECT data_type FROM information_schema.columns
		 WHERE table_schema = current_schema()
		   AND table_name = 'source_daily_stats'
		   AND column_name = 'stat_date'`,
	).Scan(&dataType)
	if errors.Is(err, stdsql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("inspect source_daily_stats.stat_date type: %w", err)
	}
	if strings.ToLower(strings.TrimSpace(dataType)) == "date" {
		return nil
	}
	if _, err := db.ExecContext(
		ctx,
		`ALTER TABLE source_daily_stats ALTER COLUMN stat_date TYPE date USING stat_date::date`,
	); err != nil {
		return fmt.Errorf("convert source_daily_stats.stat_date to date: %w", err)
	}
	return nil
}

// preMigrateUserStatusToSmallint 将存量产品库 users.status 从字符型幂等无损转换为 PostgreSQL smallint。
func preMigrateUserStatusToSmallint(ctx context.Context, db *stdsql.DB) error {
	var dataType string
	err := db.QueryRowContext(
		ctx,
		`SELECT data_type FROM information_schema.columns
		 WHERE table_schema = current_schema()
		   AND table_name = 'users'
		   AND column_name = 'status'`,
	).Scan(&dataType)
	if errors.Is(err, stdsql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("inspect users.status type: %w", err)
	}
	normalized := strings.ToLower(strings.TrimSpace(dataType))
	if normalized == "smallint" || normalized == "integer" || normalized == "bigint" {
		return nil
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin users.status migration tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `ALTER TABLE users ALTER COLUMN status DROP DEFAULT`); err != nil {
		return fmt.Errorf("drop default on users.status: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `ALTER TABLE users ALTER COLUMN status TYPE smallint USING (CASE status WHEN 'disabled' THEN 0 WHEN 'enabled' THEN 1 WHEN '0' THEN 0 WHEN '1' THEN 1 ELSE 1 END)::smallint`); err != nil {
		return fmt.Errorf("convert users.status to smallint: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `ALTER TABLE users ALTER COLUMN status SET DEFAULT 1`); err != nil {
		return fmt.Errorf("set default on users.status: %w", err)
	}
	return tx.Commit()
}

// postMigrateUserOAuthLegacyColumns 在 Ent 创建 user_oauth_bindings 表后，将存量 users.unionid/qq_id 无损迁移并清理旧列。
func postMigrateUserOAuthLegacyColumns(ctx context.Context, db *stdsql.DB) error {
	if db == nil {
		return nil
	}
	hasUnionID, err := tableHasColumn(ctx, db, "users", "unionid")
	if err != nil {
		return err
	}
	hasQQID, err := tableHasColumn(ctx, db, "users", "qq_id")
	if err != nil {
		return err
	}
	if !hasUnionID && !hasQQID {
		return nil
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin legacy oauth migration tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if hasUnionID {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO user_oauth_bindings (user_id, provider, app_type, subject_id, oauth_app_id, app_id, open_id, union_id, nickname, created_at, updated_at)
			SELECT id, 1, 1, 0, 0, 'legacy_wechat', unionid, unionid, nickname, created_at, updated_at
			FROM users
			WHERE unionid IS NOT NULL AND unionid <> ''
			ON CONFLICT DO NOTHING
		`); err != nil {
			return fmt.Errorf("migrate legacy users.unionid: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `ALTER TABLE users DROP COLUMN IF EXISTS unionid`); err != nil {
			return fmt.Errorf("drop legacy users.unionid: %w", err)
		}
	}
	if hasQQID {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO user_oauth_bindings (user_id, provider, app_type, subject_id, oauth_app_id, app_id, open_id, union_id, nickname, created_at, updated_at)
			SELECT id, 2, 1, 0, 0, 'legacy_qq', qq_id, NULL, nickname, created_at, updated_at
			FROM users
			WHERE qq_id IS NOT NULL AND qq_id <> ''
			ON CONFLICT DO NOTHING
		`); err != nil {
			return fmt.Errorf("migrate legacy users.qq_id: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `ALTER TABLE users DROP COLUMN IF EXISTS qq_id`); err != nil {
			return fmt.Errorf("drop legacy users.qq_id: %w", err)
		}
	}
	return tx.Commit()
}

// tableHasColumn 检查当前 schema 中指定表是否包含指定列。
func tableHasColumn(ctx context.Context, db *stdsql.DB, tableName, columnName string) (bool, error) {
	var exists bool
	err := db.QueryRowContext(
		ctx,
		`SELECT EXISTS(
			SELECT 1 FROM information_schema.columns
			WHERE table_schema = current_schema()
			  AND table_name = $1
			  AND column_name = $2
		)`,
		tableName,
		columnName,
	).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("inspect %s.%s column: %w", tableName, columnName, err)
	}
	return exists, nil
}
