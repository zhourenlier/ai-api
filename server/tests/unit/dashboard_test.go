package unit_test

import (
	"context"
	"testing"

	"project.com/pkg/redisx"
	rediskeys "project.com/pkg/redisx/keys"
)

func TestDashboardDAUStoreNilRedisGracefulDegrade(t *testing.T) {
	if got := rediskeys.ProductDAU(7, "2026-12-31"); got != "dau:7:2026-12-31" {
		t.Fatalf("unexpected dau redis key: %q", got)
	}
	store := redisx.NewDAUStore(nil)
	ctx := context.Background()
	store.RecordActiveUser(ctx, 7, "2026-12-31", 1001)
	if count := store.CountDAU(ctx, 7, "2026-12-31"); count != 0 {
		t.Fatalf("nil redis CountDAU expected 0, got %d", count)
	}
}
