package product

import (
	"context"
	stdsql "database/sql"
	"errors"
	"fmt"
	"strings"
)

// preMigrateProductSchema 在 Ent 自动迁移前执行幂等预迁移（包含 stat_date 转 DATE 与 users.status 转 smallint）。
func preMigrateProductSchema(ctx context.Context, db *stdsql.DB) error {
	if db == nil {
		return nil
	}
	if err := preMigrateStatDateToDate(ctx, db); err != nil {
		return err
	}
	return preMigrateUserStatusToSmallint(ctx, db)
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
