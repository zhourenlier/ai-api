// Command migrate 负责显式执行主库与全部产品子库的 PostgreSQL Ent 表结构迁移。
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"time"

	"project.com/conf"
	defaultdata "project.com/data/default"
	productdata "project.com/data/product"
)

// main 解析命令行范围参数并按序执行主库迁移或产品子库批量升级。
func main() {
	scope := flag.String("scope", "master", "迁移范围: master | products | all")
	productKey := flag.String("product", "", "仅迁移指定 product_key 的产品子库")
	sourceFilter := flag.String("source", "", "仅迁移指定配置来源的产品: default | override")
	loaded := conf.NewConfig()

	ctx := context.Background()
	master, cleanup, err := defaultdata.NewData(loaded)
	if err != nil {
		log.Fatalf("open master database: %v", err)
	}
	defer cleanup()

	switch *scope {
	case "master":
		if err := runMasterMigration(ctx, master); err != nil {
			log.Fatalf("master migration failed: %v", err)
		}
	case "products":
		if err := runProductsMigration(ctx, loaded, master, *productKey, *sourceFilter); err != nil {
			log.Fatalf("products migration finished with errors: %v", err)
		}
	case "all":
		if err := runMasterMigration(ctx, master); err != nil {
			log.Fatalf("master migration failed: %v", err)
		}
		if err := runProductsMigration(ctx, loaded, master, *productKey, *sourceFilter); err != nil {
			log.Fatalf("products migration finished with errors: %v", err)
		}
	default:
		fmt.Fprintf(os.Stderr, "unsupported --scope=%q (expected master|products|all)\n", *scope)
		os.Exit(2)
	}
	log.Println("migration complete")
}

// runMasterMigration 显式执行主库 Ent Schema 迁移。
func runMasterMigration(ctx context.Context, master *defaultdata.Data) error {
	log.Println("running master database migration...")
	if err := master.Migrate(ctx); err != nil {
		return err
	}
	log.Println("master database migration complete")
	return nil
}

// runProductsMigration 遍历已建库产品执行公共表结构升级（绝不自动建空库），单库失败不中断其他产品。
func runProductsMigration(ctx context.Context, loaded *conf.Configs, master *defaultdata.Data, targetKey, sourceFilter string) error {
	if err := loaded.Data.Product.Validate(true); err != nil {
		return fmt.Errorf("validate product database config: %w", err)
	}
	productsProvider := defaultdata.NewProductProvider(master)
	items, err := productsProvider.ListMigrated(ctx)
	if err != nil {
		return fmt.Errorf("list migrated products: %w", err)
	}
	provisioner := productdata.NewProvisioner(loaded.Data.Product)

	var failed int
	var succeeded int
	for _, item := range items {
		if targetKey != "" && item.ProductKey != targetKey {
			continue
		}
		_, src := loaded.Data.Product.ResolveProductDB(item.ProductKey)
		if sourceFilter != "" && src != sourceFilter {
			continue
		}
		version, err := provisioner.Provision(ctx, item.ProductKey, item.DbName, false)
		if err != nil {
			failed++
			log.Printf("migrate product failed: id=%d key=%s db=%s err=%v", item.ID, item.ProductKey, item.DbName, err)
			continue
		}
		if err := productsProvider.MarkReady(ctx, item.ID, version, time.Now()); err != nil {
			failed++
			log.Printf("update product schema_version failed: id=%d key=%s err=%v", item.ID, item.ProductKey, err)
			continue
		}
		succeeded++
		log.Printf("migrated product: id=%d key=%s db=%s version=%s source=%s", item.ID, item.ProductKey, item.DbName, version, src)
	}
	log.Printf("products migration summary: succeeded=%d failed=%d", succeeded, failed)
	if failed > 0 {
		return fmt.Errorf("%d product(s) failed to migrate", failed)
	}
	return nil
}
