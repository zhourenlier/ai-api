// Command seed 负责幂等同步全量权限目录、默认超级管理员及开发环境默认 test 产品（合并原 bootstrap 能力）。
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
	"project.com/conf"
	defaultdata "project.com/data/default"
	"project.com/data/default/operate"
	productdata "project.com/data/product"
	sharedmodel "project.com/model"
	adminmodel "project.com/services/admin/model"
)

const (
	defaultTestProductKey  = "test"
	defaultTestProductName = "测试产品"
	defaultTestProductDesc = "系统默认初始化的测试产品"
	minNonDevPasswordLen   = 12
)

// main 解析参数与配置，依次执行权限/超管幂等同步与可选默认 test 产品初始化。
func main() {
	skipTestProduct := flag.Bool("skip-test-product", false, "跳过默认 test 产品创建与建库迁移")
	rootOnly := flag.Bool("root-only", false, "仅同步权限目录并初始化根超级管理员（等同于原 bootstrap）")
	cfg := conf.NewConfig()

	masterData, cleanup, err := defaultdata.NewData(cfg)
	if err != nil {
		log.Fatalf("open master database: %v", err)
	}
	defer cleanup()

	ctx := context.Background()
	if err := seedPermissionsAndAdmin(ctx, cfg, masterData); err != nil {
		log.Fatalf("seed permissions and default admin: %v", err)
	}

	isDev := isDevelopmentEnv(cfg.Server.Env)
	if *rootOnly || *skipTestProduct || strings.EqualFold(os.Getenv("SEED_SKIP_TEST_PRODUCT"), "true") || !isDev {
		log.Printf("skip default test product (env=%q root_only=%v)", cfg.Server.Env, *rootOnly)
		return
	}
	if err := seedDefaultTestProduct(ctx, cfg, masterData); err != nil {
		log.Fatalf("seed default test product: %v", err)
	}
	log.Print("seed complete")
}

// isDevelopmentEnv 判断当前服务运行环境是否为本地开发模式（dev / development / local）。
func isDevelopmentEnv(env string) bool {
	switch strings.ToLower(strings.TrimSpace(env)) {
	case "dev", "development", "local":
		return true
	default:
		return false
	}
}

// resolveSeedCredentials 根据运行环境解析根管理员凭据；非开发环境强制要求显式提供不少于 12 位的强密码。
func resolveSeedCredentials(env string) (string, string, string, error) {
	username := envOrDefault("SEED_ADMIN_USERNAME", envOrDefault("BOOTSTRAP_ADMIN_USERNAME", "admin"))
	displayName := envOrDefault("SEED_ADMIN_DISPLAY_NAME", envOrDefault("BOOTSTRAP_ADMIN_DISPLAY_NAME", "超级管理员"))
	rawPassword := strings.TrimSpace(os.Getenv("SEED_ADMIN_PASSWORD"))
	if rawPassword == "" {
		rawPassword = strings.TrimSpace(os.Getenv("BOOTSTRAP_ADMIN_PASSWORD"))
	}
	if isDevelopmentEnv(env) {
		if rawPassword == "" {
			rawPassword = "123456"
		}
		return username, rawPassword, displayName, nil
	}
	if len(rawPassword) < minNonDevPasswordLen || rawPassword == "123456" {
		return "", "", "", fmt.Errorf("non-dev env %q requires SEED_ADMIN_PASSWORD with at least %d characters", env, minNonDevPasswordLen)
	}
	return username, rawPassword, displayName, nil
}

// seedPermissionsAndAdmin 幂等同步全量权限目录、刷新 root 权限组并在默认超管缺失时创建。
func seedPermissionsAndAdmin(ctx context.Context, cfg *conf.Configs, masterData *defaultdata.Data) error {
	username, password, displayName, err := resolveSeedCredentials(cfg.Server.Env)
	if err != nil {
		return err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	catalog := buildPermissionCatalog()
	ops := operate.NewAdminOperateProvider(masterData)
	created, err := ops.EnsureDefaultAdminAndPermissions(ctx, defaultdata.AdminInput{
		Username:     username,
		DisplayName:  displayName,
		PasswordHash: string(hash),
		Status:       adminmodel.StatusEnabled,
	}, catalog)
	if err != nil {
		return err
	}
	if created {
		log.Printf("synced %d permissions, updated root group, and created default admin %q", len(catalog), username)
		return nil
	}
	log.Printf("synced %d permissions and updated root group (admin %q already exists, password preserved)", len(catalog), username)
	return nil
}

// seedDefaultTestProduct 幂等确保主库存在 key=test 的默认产品，并在配置建库账号时完成建库与公共表迁移。
func seedDefaultTestProduct(ctx context.Context, cfg *conf.Configs, masterData *defaultdata.Data) error {
	products := defaultdata.NewProductProvider(masterData)
	item, err := products.GetByKey(ctx, defaultTestProductKey)
	if err != nil {
		if !defaultdata.IsNotFound(err) {
			return err
		}
		dbName, nameErr := cfg.Data.Product.BuildProductDBName(defaultTestProductKey)
		if nameErr != nil {
			return nameErr
		}
		item, err = products.Create(ctx, defaultTestProductKey, defaultTestProductName, defaultTestProductDesc, dbName, "shared")
		if err != nil {
			return err
		}
		log.Printf("created default product key=%s id=%d db=%s", item.ProductKey, item.ID, item.DbName)
	} else {
		log.Printf("default product key=%s already exists (id=%d status=%s)", item.ProductKey, item.ID, sharedmodel.ProductStatusName(item.Status))
	}

	dbCfg, _ := cfg.Data.Product.ResolveProductDB(item.ProductKey)
	if dbCfg.ProvisionSource == "" {
		log.Printf("provision_source not configured for product %s, skipping automatic db creation", item.ProductKey)
		return nil
	}

	provisioner := productdata.NewProvisioner(cfg.Data.Product)
	allowCreateDB := item.LastMigratedAt == nil
	var version string
	err = provisioner.WithLock(ctx, item.ProductKey, func(lockCtx context.Context) error {
		var provErr error
		version, provErr = provisioner.Provision(lockCtx, item.ProductKey, item.DbName, allowCreateDB)
		return provErr
	})
	if err != nil {
		return err
	}
	if err := products.MarkReady(ctx, item.ID, version, time.Now()); err != nil {
		return err
	}
	log.Printf("default product key=%s database %s ready (schema=%s)", item.ProductKey, item.DbName, version)
	return nil
}

// buildPermissionCatalog 将领域层唯一权限目录转换为数据层 Upsert 入参切片。
func buildPermissionCatalog() []defaultdata.PermissionInput {
	catalog := make([]defaultdata.PermissionInput, 0, len(adminmodel.PermissionCatalog))
	for _, perm := range adminmodel.PermissionCatalog {
		catalog = append(catalog, defaultdata.PermissionInput{
			Code:   perm.Code,
			Name:   perm.Name,
			Module: perm.Module,
		})
	}
	return catalog
}

// envOrDefault 读取非空环境变量，未配置时返回安全默认值。
func envOrDefault(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}
