package unit

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	sharedmodel "project.com/model"
	"project.com/pkg/messaging"
	"project.com/services/common"
	"project.com/services/worker/consumer"
	workerhandlers "project.com/services/worker/consumer/handlers"
)

type stubProductLookup struct {
	items map[string]common.ProductContext
}

func (s *stubProductLookup) LookupProductByKey(_ context.Context, key string) (common.ProductContext, error) {
	item, ok := s.items[key]
	if !ok {
		return common.ProductContext{}, common.ErrProductNotFound
	}
	return item, nil
}

type stubMaintenanceLookup struct {
	active map[int]*common.MaintenanceInfo
}

func (s *stubMaintenanceLookup) LookupActiveMaintenance(_ context.Context, productID int) (*common.MaintenanceInfo, error) {
	return s.active[productID], nil
}

func TestProductAndMaintenanceMiddlewares(t *testing.T) {
	gin.SetMode(gin.TestMode)
	endAt := time.Now().Add(10 * time.Minute)
	resolver := common.NewProductResolverMiddleware(&stubProductLookup{
		items: map[string]common.ProductContext{
			"app_a": {ID: 1, Key: "app_a", DBName: "prod_app_a", Status: sharedmodel.ProductStatusReady},
			"app_b": {ID: 2, Key: "app_b", DBName: "prod_app_b", Status: sharedmodel.ProductStatusReady},
		},
	})
	maintenance := common.NewProductMaintenanceMiddleware(&stubMaintenanceLookup{
		active: map[int]*common.MaintenanceInfo{
			1: {Title: "升级维护", Content: "预计 10 分钟恢复", EndAt: &endAt},
		},
	})

	router := gin.New()
	router.GET("/api/v1/demo", resolver.Handler(), maintenance.Handler(), func(ctx *gin.Context) {
		ctx.Status(http.StatusOK)
	})

	reqA := httptest.NewRequest(http.MethodGet, "/api/v1/demo", nil)
	reqA.Header.Set("X-Product-Key", "app_a")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, reqA)
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 for product under maintenance, got %d body=%s", w.Code, w.Body.String())
	}

	reqB := httptest.NewRequest(http.MethodGet, "/api/v1/demo", nil)
	reqB.Header.Set("X-Product-Key", "app_b")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, reqB)
	if w.Code != http.StatusOK {
		t.Fatalf("healthy product B status = %d", w.Code)
	}
}

func TestProductResolverLocalCacheBoundedLRU(t *testing.T) {
	gin.SetMode(gin.TestMode)
	resolver := common.NewProductResolverMiddleware(&stubProductLookup{
		items: map[string]common.ProductContext{
			"app_a": {ID: 1, Key: "app_a", DBName: "prod_app_a", Status: sharedmodel.ProductStatusReady},
		},
	}).SetMaxLocalCache(3)

	router := gin.New()
	router.GET("/ping", resolver.Handler(), func(ctx *gin.Context) {
		ctx.Status(http.StatusOK)
	})

	keys := []string{"app_a", "ghost_1", "ghost_2", "ghost_3", "ghost_4", "ghost_5"}
	for _, key := range keys {
		req := httptest.NewRequest(http.MethodGet, "/ping", nil)
		req.Header.Set("X-Product-Key", key)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
	}
	if got := resolver.LocalCacheCount(); got != 3 {
		t.Fatalf("expected bounded local cache count 3, got %d", got)
	}
}

type stubProvisionStateStore struct {
	state  workerhandlers.ProductProvisionState
	failed bool
}

func (s *stubProvisionStateStore) GetProduct(context.Context, int) (workerhandlers.ProductProvisionState, error) {
	return s.state, nil
}
func (s *stubProvisionStateStore) MarkProvisioning(context.Context, int) (bool, error) {
	return true, nil
}
func (s *stubProvisionStateStore) MarkReady(context.Context, int, string, time.Time) error {
	return nil
}
func (s *stubProvisionStateStore) MarkFailed(context.Context, int, string) error {
	s.failed = true
	return nil
}

type stubProvisioner struct{ err error }

func (s *stubProvisioner) WithLock(ctx context.Context, _ string, fn func(context.Context) error) error {
	return fn(ctx)
}
func (s *stubProvisioner) Provision(context.Context, string, string, bool) (string, error) {
	return "", s.err
}

func TestProductProvisionHandlerPreventsEmptyDBCreation(t *testing.T) {
	migrated := time.Now().Add(-time.Hour)
	store := &stubProvisionStateStore{
		state: workerhandlers.ProductProvisionState{
			ID:             1,
			ProductKey:     "app_a",
			DBName:         "prod_app_a",
			Status:         sharedmodel.ProductStatusFailed,
			LastMigratedAt: &migrated,
		},
	}
	handler := workerhandlers.NewProductProvisionHandler(store, &stubProvisioner{err: workerhandlers.ErrProvisionDatabaseMissing}, nil)
	payload, _ := json.Marshal(messaging.ProductProvisionPayload{ProductID: 1, ProductKey: "app_a", DBName: "prod_app_a"})
	err := handler.Handle(context.Background(), messaging.Event{
		ID:         "evt-1",
		Type:       messaging.EventProductProvisionRequested,
		Version:    1,
		OccurredAt: time.Now(),
		Payload:    payload,
	})
	if !consumer.IsPermanent(err) || !store.failed {
		t.Fatalf("expected permanent error and failed state when existing product DB is missing, got err=%v failed=%v", err, store.failed)
	}
}
