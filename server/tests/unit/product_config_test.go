package unit

import (
	"strings"
	"testing"
	"time"

	"project.com/conf"
)

func TestProductConfigOverridesAndSanitize(t *testing.T) {
	dataCfg := conf.Data{
		DBPrefix: "project_",
		Database: conf.Database{
			Driver: "postgres",
			Source: "postgres://u:secret@127.0.0.1:5432/{db}?sslmode=disable",
		},
	}
	if dataCfg.MasterDBName() != "project_master" {
		t.Fatalf("expected master db name project_master, got %s", dataCfg.MasterDBName())
	}
	if !strings.Contains(dataCfg.DefaultDatabase().Source, "/project_master?") {
		t.Fatalf("expected master dsn placeholder replaced, got %s", dataCfg.DefaultDatabase().Source)
	}
	cfg := conf.ProductData{
		DBPrefix: "project_",
		Default: conf.ProductDBConfig{
			SourceTemplate:  "postgres://u:secret@127.0.0.1:5432/{db}?sslmode=disable",
			ProvisionSource: "postgres://admin:secret@127.0.0.1:5432/postgres?sslmode=disable",
			MaxOpenConns:    10,
			MaxIdleConns:    2,
			ConnMaxIdleTime: 5 * time.Minute,
			ConnMaxLifetime: 30 * time.Minute,
		},
		Overrides: map[string]conf.ProductDBConfig{
			"app_a": {
				SourceTemplate:  "postgres://ua:p1@10.0.0.8:5432/{db}?sslmode=disable",
				ProvisionSource: "postgres://aa:p2@10.0.0.8:5432/postgres?sslmode=disable",
				MaxOpenConns:    20,
			},
		},
	}
	if dbName, err := cfg.BuildProductDBName("test"); err != nil || dbName != "project_test" {
		t.Fatalf("expected product db name project_test, got %q err=%v", dbName, err)
	}
	if err := cfg.Validate(true); err != nil {
		t.Fatalf("expected valid product config, got %v", err)
	}
	resolvedA, srcA := cfg.ResolveProductDB("app_a")
	if srcA != conf.ProductDBSourceOverride || resolvedA.MaxOpenConns != 20 || resolvedA.MaxIdleConns != 2 {
		t.Fatalf("unexpected override merge: src=%s cfg=%+v", srcA, resolvedA)
	}
	_, srcB := cfg.ResolveProductDB("app_b")
	if srcB != conf.ProductDBSourceDefault {
		t.Fatalf("expected default source for app_b, got %s", srcB)
	}
	if sanitized := conf.SanitizeDSN("postgres://user:supersecret@127.0.0.1:5432/prod_a?sslmode=disable"); strings.Contains(sanitized, "supersecret") || sanitized != "postgres://***@127.0.0.1:5432/prod_a?sslmode=disable" {
		t.Fatalf("unexpected sanitized dsn: %s", sanitized)
	}
	cfg.Overrides["INVALID-KEY"] = conf.ProductDBConfig{SourceTemplate: "postgres://a@1.1.1.1:5432/{db}"}
	if err := cfg.Validate(false); err == nil {
		t.Fatal("expected invalid override key error")
	}
}
