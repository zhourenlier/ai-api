package unit

import (
	"io/fs"
	"strings"
	"testing"
	"time"

	"project.com/conf"
	productdata "project.com/data/product"
	"project.com/migrations"
	"project.com/pkg/atlasmigrate"
)

func TestEmbeddedAtlasMigrationsAndPartitionDDL(t *testing.T) {
	masterEntries, err := fs.ReadDir(migrations.MasterFS, "master")
	if err != nil {
		t.Fatalf("read embedded master migrations: %v", err)
	}
	var hasMasterSQL, hasMasterSum bool
	for _, entry := range masterEntries {
		if strings.HasSuffix(entry.Name(), ".sql") {
			hasMasterSQL = true
		}
		if entry.Name() == "atlas.sum" {
			hasMasterSum = true
		}
	}
	if !hasMasterSQL || !hasMasterSum {
		t.Fatalf("expected master migrations to contain .sql and atlas.sum, got sql=%v sum=%v", hasMasterSQL, hasMasterSum)
	}

	productSQL, err := fs.ReadFile(migrations.ProductFS, "product/20261225000001_init.sql")
	if err != nil {
		t.Fatalf("read embedded product init migration: %v", err)
	}
	text := string(productSQL)
	for _, needle := range []string{
		`CREATE TABLE "source_event_logs"`,
		`PARTITION BY RANGE ("created_at")`,
		`CREATE TABLE "source_event_logs_default" PARTITION OF "source_event_logs" DEFAULT`,
		`CREATE TABLE "user_operation_logs"`,
		`CREATE TABLE "user_operation_logs_default" PARTITION OF "user_operation_logs" DEFAULT`,
	} {
		if !strings.Contains(text, needle) {
			t.Fatalf("expected product init SQL to contain %q", needle)
		}
	}
	if _, err := fs.ReadFile(migrations.ProductFS, "product/atlas.sum"); err != nil {
		t.Fatalf("expected embedded product atlas.sum: %v", err)
	}
}

func TestMonthlyPartitionWindowsAndExpiryParsing(t *testing.T) {
	loc := time.FixedZone("Asia/Shanghai", 8*3600)
	now := time.Date(2026, 12, 25, 9, 30, 0, 0, loc)

	windows, err := productdata.BuildMonthlyPartitionWindows(productdata.TableSourceEventLogs, loc, now, 3)
	if err != nil {
		t.Fatalf("BuildMonthlyPartitionWindows error: %v", err)
	}
	if len(windows) != 4 {
		t.Fatalf("expected 4 windows (current + 3 ahead), got %d", len(windows))
	}
	expectedNames := []string{
		"source_event_logs_2026_12",
		"source_event_logs_2027_01",
		"source_event_logs_2027_02",
		"source_event_logs_2027_03",
	}
	for i, want := range expectedNames {
		if windows[i].PartitionName != want {
			t.Fatalf("window[%d] name=%q, want %q", i, windows[i].PartitionName, want)
		}
	}
	if !windows[0].StartAt.Equal(time.Date(2026, 12, 1, 0, 0, 0, 0, loc)) {
		t.Fatalf("unexpected start time: %v", windows[0].StartAt)
	}
	if !windows[0].EndAt.Equal(time.Date(2027, 1, 1, 0, 0, 0, 0, loc)) {
		t.Fatalf("unexpected end time: %v", windows[0].EndAt)
	}

	if _, err := productdata.BuildMonthlyPartitionWindows("users", loc, now, 3); err == nil {
		t.Fatalf("expected unsupported table users to fail validation")
	}

	endAt, ok := productdata.ParseMonthlyPartitionEnd(productdata.TableSourceEventLogs, "source_event_logs_2026_09", loc)
	if !ok {
		t.Fatalf("expected valid partition name to parse")
	}
	if !endAt.Equal(time.Date(2026, 10, 1, 0, 0, 0, 0, loc)) {
		t.Fatalf("unexpected partition end: %v", endAt)
	}
	if _, ok := productdata.ParseMonthlyPartitionEnd(productdata.TableSourceEventLogs, "source_event_logs_default", loc); ok {
		t.Fatalf("expected default partition to be skipped by monthly parser")
	}
	if _, ok := productdata.ParseMonthlyPartitionEnd(productdata.TableSourceEventLogs, "user_operation_logs_2026_09", loc); ok {
		t.Fatalf("expected mismatched parent table partition to be rejected")
	}
}

func TestAtlasBinaryAndLogPartitionConfigDefaults(t *testing.T) {
	if _, err := atlasmigrate.ResolveBinary(); err != nil {
		t.Fatalf("expected atlas CLI in PATH: %v", err)
	}
	var toggle conf.LogPartitionTask
	if !toggle.IsEnabled() {
		t.Fatalf("expected LogPartitionTask to be enabled by default")
	}
	disabled := false
	toggle.Enabled = &disabled
	if toggle.IsEnabled() {
		t.Fatalf("expected explicit disabled LogPartitionTask to return false")
	}
}
