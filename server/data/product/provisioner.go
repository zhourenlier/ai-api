package product

import (
	"context"
	stdsql "database/sql"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	"github.com/jackc/pgx/v5/pgconn"
	_ "github.com/jackc/pgx/v5/stdlib"
	"project.com/conf"
	"project.com/data/product/ent"
)

var (
	// ErrInvalidProvisionTarget 表示产品标识或数据库名不满足白名单规则。
	ErrInvalidProvisionTarget = errors.New("invalid provision target")
	// ErrProductDatabaseMissing 表示已建库成功过的产品在当前配置指向的实例上找不到数据库，严禁自动建空库。
	ErrProductDatabaseMissing = errors.New("product database missing on configured instance")
	// ErrProvisionLockBusy 表示同一产品的建库命名锁已被其他 Worker 占用。
	ErrProvisionLockBusy = errors.New("product provision lock busy")
)

type provisionConnKey struct{}

type heldProvisionConn struct {
	source string
	conn   *stdsql.Conn
}

// Provisioner 负责产品独立数据库的受控建库与公共表结构迁移；高权限连接用完即关，绝不进入连接池缓存。
type Provisioner struct {
	cfg conf.ProductData
}

// NewProvisioner 创建产品库建库与迁移执行器。
func NewProvisioner(cfg conf.ProductData) *Provisioner {
	return &Provisioner{cfg: cfg}
}

// WithLock 在目标 PostgreSQL 实例上申请会话级咨询锁，确保同一产品同一时刻仅有一个建库任务执行。
func (p *Provisioner) WithLock(ctx context.Context, productKey string, fn func(context.Context) error) error {
	if !conf.IsValidProductKey(productKey) {
		return fmt.Errorf("%w: %q", ErrInvalidProvisionTarget, productKey)
	}
	dbCfg, _ := p.cfg.ResolveProductDB(productKey)
	if dbCfg.ProvisionSource == "" {
		return fmt.Errorf("provision_source is required for product %q", productKey)
	}
	db, err := stdsql.Open("pgx", dbCfg.ProvisionSource)
	if err != nil {
		return fmt.Errorf("open provision lock db (%s): %w", conf.SanitizeDSN(dbCfg.ProvisionSource), err)
	}
	defer func() { _ = db.Close() }()

	conn, err := db.Conn(ctx)
	if err != nil {
		return fmt.Errorf("acquire provision lock conn: %w", err)
	}
	defer func() { _ = conn.Close() }()

	lockName := "product_provision:" + productKey
	var acquired bool
	if err := conn.QueryRowContext(ctx, `SELECT pg_try_advisory_lock(hashtext($1))`, lockName).Scan(&acquired); err != nil {
		return fmt.Errorf("get provision lock: %w", err)
	}
	if !acquired {
		return ErrProvisionLockBusy
	}
	defer func() {
		releaseCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _ = conn.ExecContext(releaseCtx, `SELECT pg_advisory_unlock(hashtext($1))`, lockName)
	}()
	lockCtx := context.WithValue(ctx, provisionConnKey{}, heldProvisionConn{source: dbCfg.ProvisionSource, conn: conn})
	return fn(lockCtx)
}

// Provision 执行单个产品的建库（仅当 allowCreateDB 为 true）与公共表结构迁移，返回最新 Schema 版本。
// 关键约束：已建库成功过的产品（last_migrated_at 非空）必须传 allowCreateDB=false，若库不存在直接报错，绝不建空库。
func (p *Provisioner) Provision(ctx context.Context, productKey, dbName string, allowCreateDB bool) (string, error) {
	expectedDB, err := p.cfg.BuildProductDBName(productKey)
	if err != nil || dbName != expectedDB {
		return "", fmt.Errorf("%w: key=%q db=%q", ErrInvalidProvisionTarget, productKey, dbName)
	}
	dbCfg, _ := p.cfg.ResolveProductDB(productKey)
	if dbCfg.ProvisionSource == "" {
		return "", fmt.Errorf("provision_source is required for product %q", productKey)
	}

	timeout := p.cfg.ProvisionTimeout
	if timeout <= 0 {
		timeout = 5 * time.Minute
	}
	opCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	var adminExec interface {
		QueryRowContext(context.Context, string, ...any) *stdsql.Row
		ExecContext(context.Context, string, ...any) (stdsql.Result, error)
	}
	if held, ok := ctx.Value(provisionConnKey{}).(heldProvisionConn); ok && held.source == dbCfg.ProvisionSource && held.conn != nil {
		adminExec = held.conn
	} else {
		adminDB, openErr := stdsql.Open("pgx", dbCfg.ProvisionSource)
		if openErr != nil {
			return "", fmt.Errorf("open provision connection (%s): %w", conf.SanitizeDSN(dbCfg.ProvisionSource), openErr)
		}
		defer func() { _ = adminDB.Close() }()
		adminExec = adminDB
	}

	exists, err := databaseExists(opCtx, adminExec, dbName)
	if err != nil {
		return "", fmt.Errorf("check product database %q: %w", dbName, err)
	}
	if !exists {
		if !allowCreateDB {
			return "", fmt.Errorf("%w: %s", ErrProductDatabaseMissing, dbName)
		}
		createSQL := fmt.Sprintf(`CREATE DATABASE "%s" ENCODING 'UTF8'`, dbName)
		if _, err := adminExec.ExecContext(opCtx, createSQL); err != nil && !isDuplicateDatabaseError(err) {
			return "", fmt.Errorf("create product database %q: %w", dbName, err)
		}
	}

	targetDSN, err := buildTargetProvisionDSN(dbCfg.ProvisionSource, dbName)
	if err != nil {
		return "", err
	}
	targetDB, err := stdsql.Open("pgx", targetDSN)
	if err != nil {
		return "", fmt.Errorf("open product schema migration driver (%s): %w", conf.SanitizeDSN(targetDSN), err)
	}
	if err := preMigrateProductSchema(opCtx, targetDB); err != nil {
		_ = targetDB.Close()
		return "", fmt.Errorf("pre-migrate product schema %q: %w", dbName, err)
	}
	driver := entsql.OpenDB(dialect.Postgres, targetDB)
	defer func() { _ = driver.Close() }()

	client := ent.NewClient(ent.Driver(driver))
	if err := client.Schema.Create(opCtx); err != nil {
		return "", fmt.Errorf("migrate product schema %q: %w", dbName, err)
	}
	if err := postMigrateUserOAuthLegacyColumns(opCtx, targetDB); err != nil {
		return "", fmt.Errorf("post-migrate legacy oauth columns %q: %w", dbName, err)
	}
	if err := ensureDefaultOnClient(opCtx, client); err != nil {
		return "", fmt.Errorf("seed default source %q: %w", dbName, err)
	}
	if err := ensureDefaultAuthSettingOnClient(opCtx, client); err != nil {
		return "", fmt.Errorf("seed default auth setting %q: %w", dbName, err)
	}
	return ProductSchemaVersion, nil
}

// isDuplicateDatabaseError 判断错误是否为 PostgreSQL 42P04（数据库已存在），保证并发建库幂等。
func isDuplicateDatabaseError(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "42P04"
}

// databaseExists 查询目标 PostgreSQL 实例的 pg_database 系统目录判断数据库是否已存在。
func databaseExists(ctx context.Context, db interface {
	QueryRowContext(context.Context, string, ...any) *stdsql.Row
}, dbName string) (bool, error) {
	var exists bool
	if err := db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM pg_database WHERE datname = $1)`, dbName).Scan(&exists); err != nil {
		return false, err
	}
	return exists, nil
}

// buildTargetProvisionDSN 将指向维护库的 PostgreSQL 建库 DSN 转换为指向目标产品库的 DSN，用于执行公共表 DDL。
func buildTargetProvisionDSN(provisionSource, dbName string) (string, error) {
	if strings.Contains(provisionSource, "{db}") {
		return strings.ReplaceAll(provisionSource, "{db}", dbName), nil
	}
	parsed, err := url.Parse(provisionSource)
	if err != nil || parsed.Host == "" {
		return "", fmt.Errorf("invalid provision_source URL (%s)", conf.SanitizeDSN(provisionSource))
	}
	parsed.Path = "/" + dbName
	return parsed.String(), nil
}
