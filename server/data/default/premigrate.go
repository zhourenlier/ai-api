package data

import (
	"context"
	stdsql "database/sql"
	"errors"
	"fmt"
	"strings"
)

type statusColumnMigration struct {
	table      string
	caseExpr   string
	defaultVal int
}

// preMigrateMasterSchema 在主库 Ent 自动迁移前，将存量字符型 status 列幂等无损转换为 PostgreSQL smallint。
func preMigrateMasterSchema(ctx context.Context, db *stdsql.DB) error {
	if db == nil {
		return nil
	}
	specs := []statusColumnMigration{
		{
			table:      "admins",
			caseExpr:   `CASE status WHEN 'disabled' THEN 0 WHEN 'enabled' THEN 1 WHEN 'deleted' THEN 2 WHEN '0' THEN 0 WHEN '1' THEN 1 WHEN '2' THEN 2 ELSE 1 END`,
			defaultVal: 1,
		},
		{
			table:      "products",
			caseExpr:   `CASE status WHEN 'disabled' THEN 0 WHEN 'pending' THEN 1 WHEN 'provisioning' THEN 2 WHEN 'ready' THEN 3 WHEN 'failed' THEN 4 WHEN '0' THEN 0 WHEN '1' THEN 1 WHEN '2' THEN 2 WHEN '3' THEN 3 WHEN '4' THEN 4 ELSE 1 END`,
			defaultVal: 1,
		},
		{
			table:      "maintenance_notices",
			caseExpr:   `CASE status WHEN 'disabled' THEN 0 WHEN 'enabled' THEN 1 WHEN '0' THEN 0 WHEN '1' THEN 1 ELSE 0 END`,
			defaultVal: 0,
		},
		{
			table:      "outbox_events",
			caseExpr:   `CASE status WHEN 'pending' THEN 1 WHEN 'sent' THEN 2 WHEN 'dead' THEN 3 WHEN '1' THEN 1 WHEN '2' THEN 2 WHEN '3' THEN 3 ELSE 1 END`,
			defaultVal: 1,
		},
	}
	for _, spec := range specs {
		if err := migrateStatusColumnToSmallint(ctx, db, spec); err != nil {
			return err
		}
	}
	return nil
}

// migrateStatusColumnToSmallint 检查单表 status 列当前数据类型，仅当仍为字符类型时在事务内完成无损类型转换。
func migrateStatusColumnToSmallint(ctx context.Context, db *stdsql.DB, spec statusColumnMigration) error {
	var dataType string
	err := db.QueryRowContext(
		ctx,
		`SELECT data_type FROM information_schema.columns
		 WHERE table_schema = current_schema()
		   AND table_name = $1
		   AND column_name = 'status'`,
		spec.table,
	).Scan(&dataType)
	if errors.Is(err, stdsql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("inspect %s.status type: %w", spec.table, err)
	}
	normalized := strings.ToLower(strings.TrimSpace(dataType))
	if normalized == "smallint" || normalized == "integer" || normalized == "bigint" {
		return nil
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin %s.status migration tx: %w", spec.table, err)
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, fmt.Sprintf(`ALTER TABLE "%s" ALTER COLUMN status DROP DEFAULT`, spec.table)); err != nil {
		return fmt.Errorf("drop default on %s.status: %w", spec.table, err)
	}
	alterSQL := fmt.Sprintf(`ALTER TABLE "%s" ALTER COLUMN status TYPE smallint USING (%s)::smallint`, spec.table, spec.caseExpr)
	if _, err := tx.ExecContext(ctx, alterSQL); err != nil {
		return fmt.Errorf("convert %s.status to smallint: %w", spec.table, err)
	}
	if _, err := tx.ExecContext(ctx, fmt.Sprintf(`ALTER TABLE "%s" ALTER COLUMN status SET DEFAULT %d`, spec.table, spec.defaultVal)); err != nil {
		return fmt.Errorf("set default on %s.status: %w", spec.table, err)
	}
	return tx.Commit()
}
