// Package data is the only business layer allowed to build Ent queries.
package data

import (
	"context"
	"fmt"

	"entgo.io/ent/dialect"
	"entgo.io/ent/dialect/sql"
	_ "github.com/go-sql-driver/mysql"
	"github.com/google/wire"
	"project.com/conf"
	"project.com/data/default/ent"
)

var ProviderSet = wire.NewSet(
	NewData,
	NewAdminProvider,
	NewAdminGroupProvider,
	NewAdminLoginLogProvider,
	NewAdminOperationLogProvider,
	NewAdminSessionProvider,
	NewPermissionProvider,
	NewProcessedMessageProvider,
)

type Data struct {
	client *ent.Client
	driver dialect.Driver
}

// NewData 打开默认 MySQL Ent 客户端，并返回关闭资源的清理函数。
func NewData(config *conf.Configs) (*Data, func(), error) {
	database := config.Data.DefaultDatabase()
	if database.Driver == "" || database.Source == "" {
		return nil, nil, fmt.Errorf("data.database.driver and data.database.source are required")
	}
	driver, err := sql.Open(database.Driver, database.Source)
	if err != nil {
		return nil, nil, fmt.Errorf("open mysql: %w", err)
	}
	client := ent.NewClient(ent.Driver(driver))
	return &Data{client: client, driver: driver}, func() { _ = client.Close() }, nil
}

// WithTx 在事务绑定的 Data 上执行跨表操作；回调失败必须回滚，提交失败不得被吞没。
func (d *Data) WithTx(ctx context.Context, fn func(*Data) error) error {
	tx, err := d.client.Tx(ctx)
	if err != nil {
		return err
	}
	if err := fn(&Data{client: tx.Client()}); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

// AdminGroupCounts 使用单次聚合查询返回每个管理员组的成员数量。
func (d *Data) AdminGroupCounts(ctx context.Context) (map[int]int, error) {
	if d.driver == nil {
		return nil, fmt.Errorf("data driver is unavailable")
	}
	var rows sql.Rows
	if err := d.driver.Query(ctx, "SELECT admin_group_id, COUNT(*) FROM admin_groups GROUP BY admin_group_id", []any{}, &rows); err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make(map[int]int)
	for rows.Next() {
		var id, count int
		if err := rows.Scan(&id, &count); err != nil {
			return nil, err
		}
		result[id] = count
	}
	return result, rows.Err()
}

// Migrate is called only by the explicit migration command.
// Migrate 显式执行 Ent schema 迁移，服务启动流程不得调用。
func (d *Data) Migrate(ctx context.Context) error { return d.client.Schema.Create(ctx) }
