package product

import (
	"context"
	stdsql "database/sql"
	"log/slog"
	"net/url"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"project.com/conf"
	"project.com/pkg/observability"
)

// InspectProduct 描述启动自检所需的最小产品信息。
type InspectProduct struct {
	ID         int
	ProductKey string
	DBName     string
}

// InspectDatabaseLocations 启动期按实例分组查一次 pg_database，校验已建库产品的库是否存在于当前配置指向的实例。
// 发现缺失时仅记录 ERROR 日志与指标，不阻断服务启动以免影响其他正常产品。
func InspectDatabaseLocations(ctx context.Context, cfg conf.ProductData, products []InspectProduct, logger *slog.Logger, metrics *observability.Metrics) int {
	if logger == nil {
		logger = slog.Default()
	}
	knownKeys := make(map[string]struct{}, len(products))
	type instanceGroup struct {
		checkDSN string
		items    []InspectProduct
	}
	groups := make(map[string]*instanceGroup)

	for _, item := range products {
		knownKeys[item.ProductKey] = struct{}{}
		dbCfg, _ := cfg.ResolveProductDB(item.ProductKey)
		checkDSN := dbCfg.ProvisionSource
		if checkDSN == "" {
			var err error
			checkDSN, err = dbCfg.BuildProductDSN("postgres")
			if err != nil {
				logger.Error("product db inspect dsn invalid", "product_id", item.ID, "product_key", item.ProductKey, "error", err)
				metrics.Increment(observability.ProductDBLocationMismatch)
				continue
			}
		}
		instanceKey := extractInstanceKey(checkDSN)
		grp, ok := groups[instanceKey]
		if !ok {
			grp = &instanceGroup{checkDSN: checkDSN}
			groups[instanceKey] = grp
		}
		grp.items = append(grp.items, item)
	}

	for overrideKey := range cfg.Overrides {
		if _, ok := knownKeys[overrideKey]; !ok {
			logger.Info("override configured for unprovisioned product", "product_key", overrideKey)
		}
	}

	mismatches := 0
	for instanceKey, grp := range groups {
		schemata, err := listSchemata(ctx, grp.checkDSN)
		if err != nil {
			logger.Error("product db inspect instance failed", "instance", instanceKey, "error", err)
			mismatches += len(grp.items)
			metrics.Add(observability.ProductDBLocationMismatch, uint64(len(grp.items)))
			continue
		}
		for _, item := range grp.items {
			if _, ok := schemata[item.DBName]; !ok {
				mismatches++
				metrics.Increment(observability.ProductDBLocationMismatch)
				logger.Error("product database missing on configured instance",
					"product_id", item.ID,
					"product_key", item.ProductKey,
					"db_name", item.DBName,
					"instance", instanceKey,
					"code", "PRODUCT_DB_UNAVAILABLE",
				)
			}
		}
	}
	return mismatches
}

// listSchemata 查询单个 PostgreSQL 实例上的全部非模板数据库名集合。
func listSchemata(ctx context.Context, dsn string) (map[string]struct{}, error) {
	queryCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	db, err := stdsql.Open("pgx", dsn)
	if err != nil {
		return nil, err
	}
	defer func() { _ = db.Close() }()
	rows, err := db.QueryContext(queryCtx, `SELECT datname FROM pg_database WHERE datistemplate = false`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	result := make(map[string]struct{})
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		result[name] = struct{}{}
	}
	return result, rows.Err()
}

// extractInstanceKey 从 PostgreSQL DSN 提取脱敏后的 host:port 标识用于按实例分组。
func extractInstanceKey(dsn string) string {
	if parsed, err := url.Parse(dsn); err == nil && parsed.Host != "" {
		return parsed.Host
	}
	return conf.SanitizeDSN(dsn)
}
