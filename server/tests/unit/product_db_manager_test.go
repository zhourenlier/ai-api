package unit

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"project.com/conf"
	productdata "project.com/data/product"
	sharedmodel "project.com/model"
	"project.com/pkg/observability"
)

type stubMetaLookup struct {
	metas map[int]productdata.ProductMeta
}

func (s *stubMetaLookup) LookupProductByID(_ context.Context, id int) (productdata.ProductMeta, error) {
	m, ok := s.metas[id]
	if !ok {
		return productdata.ProductMeta{}, productdata.ErrProductNotFound
	}
	return m, nil
}

func TestProductDBManagerReuseAndLRU(t *testing.T) {
	var opened atomic.Int32
	cfg := conf.ProductData{
		MaxCachedPools: 2,
		Default:        conf.ProductDBConfig{SourceTemplate: "postgres://u:p@127.0.0.1:5432/{db}?sslmode=disable"},
	}
	lookup := &stubMetaLookup{metas: map[int]productdata.ProductMeta{
		1: {ID: 1, ProductKey: "app_a", DBName: "prod_app_a", Status: sharedmodel.ProductStatusReady},
		2: {ID: 2, ProductKey: "app_b", DBName: "prod_app_b", Status: sharedmodel.ProductStatusReady},
		3: {ID: 3, ProductKey: "app_c", DBName: "prod_app_c", Status: sharedmodel.ProductStatusReady},
	}}
	mgr := productdata.NewProductDBManagerWithOpener(cfg, lookup, func(_ context.Context, productID int, _ string, _ conf.ProductDBConfig) (*productdata.ProductData, error) {
		opened.Add(1)
		return productdata.NewProductData(productID, nil, nil), nil
	}, observability.NewMetrics())
	defer func() { _ = mgr.Close() }()

	p1, err := mgr.Get(context.Background(), 1)
	if err != nil {
		t.Fatalf("Get(1) failed: %v", err)
	}
	p1Again, err := mgr.Get(context.Background(), 1)
	if err != nil || p1 != p1Again || opened.Load() != 1 {
		t.Fatalf("expected reused pool for product 1, opened=%d", opened.Load())
	}
	_, _ = mgr.Get(context.Background(), 2)
	_, _ = mgr.Get(context.Background(), 3)
	if mgr.CachedCount() != 2 {
		t.Fatalf("expected LRU cap of 2, got %d", mgr.CachedCount())
	}
	mgr.Evict(3)
	if mgr.CachedCount() != 1 {
		t.Fatalf("expected 1 cached pool after evict, got %d", mgr.CachedCount())
	}
}

func TestProductDBManagerDelayedEvictAndStatusCheck(t *testing.T) {
	cfg := conf.ProductData{
		MaxCachedPools: 2,
		Default:        conf.ProductDBConfig{SourceTemplate: "postgres://u:p@127.0.0.1:5432/{db}?sslmode=disable"},
	}
	lookup := &stubMetaLookup{metas: map[int]productdata.ProductMeta{
		1: {ID: 1, ProductKey: "app_a", DBName: "prod_app_a", Status: sharedmodel.ProductStatusReady},
		2: {ID: 2, ProductKey: "app_b", DBName: "prod_app_b", Status: sharedmodel.ProductStatusReady},
		3: {ID: 3, ProductKey: "app_c", DBName: "prod_app_c", Status: sharedmodel.ProductStatusReady},
	}}
	mgr := productdata.NewProductDBManagerWithOpener(cfg, lookup, func(_ context.Context, productID int, _ string, _ conf.ProductDBConfig) (*productdata.ProductData, error) {
		return productdata.NewProductData(productID, nil, nil), nil
	}, observability.NewMetrics()).SetEvictGrace(40 * time.Millisecond).SetMetaTTL(15 * time.Millisecond)
	defer func() { _ = mgr.Close() }()

	if _, err := mgr.Get(context.Background(), 1); err != nil {
		t.Fatalf("Get(1) failed: %v", err)
	}
	if _, err := mgr.Get(context.Background(), 2); err != nil {
		t.Fatalf("Get(2) failed: %v", err)
	}
	if _, err := mgr.Get(context.Background(), 3); err != nil {
		t.Fatalf("Get(3) failed: %v", err)
	}
	if mgr.PendingCloseCount() != 1 {
		t.Fatalf("expected 1 pool in delayed close grace period, got %d", mgr.PendingCloseCount())
	}
	time.Sleep(80 * time.Millisecond)
	if mgr.PendingCloseCount() != 0 {
		t.Fatalf("expected delayed close pool to be closed after grace period, got %d", mgr.PendingCloseCount())
	}

	lookup.metas[2] = productdata.ProductMeta{ID: 2, ProductKey: "app_b", DBName: "prod_app_b", Status: sharedmodel.ProductStatusDisabled}
	time.Sleep(25 * time.Millisecond)
	if _, err := mgr.Get(context.Background(), 2); !errors.Is(err, productdata.ErrProductNotReady) {
		t.Fatalf("expected ErrProductNotReady for disabled cached product, got %v", err)
	}
	if mgr.CachedCount() != 1 {
		t.Fatalf("expected disabled product pool evicted from cache, got %d", mgr.CachedCount())
	}
}
