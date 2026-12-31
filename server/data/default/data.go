// Package data 是主库唯一允许构建 Ent 查询与事务编排的数据访问层。
package data

import (
	"context"
	stdsql "database/sql"
	"fmt"

	"entgo.io/ent/dialect"
	"entgo.io/ent/dialect/sql"
	"github.com/google/wire"
	_ "github.com/jackc/pgx/v5/stdlib"
	"project.com/conf"
	"project.com/data/default/ent"
	"project.com/pkg/atlasmigrate"
)

// ProviderSet 聚合主库客户端与全部表级 Provider，供 Wire 依赖注入使用。
var ProviderSet = wire.NewSet(
	NewData,
	NewAdminProvider,
	NewAdminGroupProvider,
	NewAdminLoginLogProvider,
	NewAdminOperationLogProvider,
	NewAdminSessionProvider,
	NewPermissionProvider,
	NewProcessedMessageProvider,
	NewProductProvider,
	NewMaintenanceNoticeProvider,
	NewOutboxEventProvider,
	NewOAuthSubjectProvider,
	NewOAuthAppProvider,
	NewProductOAuthAppProvider,
	NewPaymentAccountProvider,
	NewDashboardProvider,
)

// Data 封装主库 Ent 客户端、底层 SQL 驱动与数据源 DSN，供表级 Provider 与受控 Atlas 迁移共享。
type Data struct {
	client *ent.Client
	driver dialect.Driver
	sqlDB  *stdsql.DB
	source string
}

// NewData 打开主库 PostgreSQL Ent 客户端，并返回进程退出时关闭资源的清理函数。
func NewData(config *conf.Configs) (*Data, func(), error) {
	database := config.Data.DefaultDatabase()
	if database.Driver == "" || database.Source == "" {
		return nil, nil, fmt.Errorf("data.database.driver and data.database.source are required")
	}
	var (
		driver *sql.Driver
		err    error
	)
	switch database.Driver {
	case dialect.Postgres, "pgx", "postgresql":
		rawDB, openErr := stdsql.Open("pgx", database.Source)
		if openErr != nil {
			return nil, nil, fmt.Errorf("open postgres: %w", openErr)
		}
		driver = sql.OpenDB(dialect.Postgres, rawDB)
	default:
		driver, err = sql.Open(database.Driver, database.Source)
		if err != nil {
			return nil, nil, fmt.Errorf("open database: %w", err)
		}
	}
	client := ent.NewClient(ent.Driver(driver))
	return &Data{client: client, driver: driver, sqlDB: driver.DB(), source: database.Source}, func() { _ = client.Close() }, nil
}

// SQLDB 返回主库底层 *sql.DB，供 FOR UPDATE SKIP LOCKED、命名锁与分批删除使用。
func (d *Data) SQLDB() *stdsql.DB {
	return d.sqlDB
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

// Migrate 显式通过 Atlas CLI 执行主库版本化 SQL 迁移，仅允许 cmd/migrate 调用，服务启动流程不得调用。
func (d *Data) Migrate(ctx context.Context) error {
	_, err := atlasmigrate.ApplyMaster(ctx, d.source)
	return err
}

// IsNotFound 判断底层持久化错误是否为主库记录不存在，供上层解耦 Ent 导入。
func IsNotFound(err error) bool { return ent.IsNotFound(err) }
