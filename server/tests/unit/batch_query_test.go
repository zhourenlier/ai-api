package unit

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/gin-gonic/gin"
	"project.com/pkg/httpx"
	adminv1 "project.com/services/admin/api/v1"
	apiv1 "project.com/services/api/api/v1"
)

func TestAdminBatchQueryConcurrencyAndPartialFailure(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	group := engine.Group("/admin/v1")
	group.GET("/products", func(ctx *gin.Context) {
		httpx.Success(ctx, map[string]any{
			"status": ctx.Query("status"),
			"page":   ctx.Query("page"),
			"auth":   ctx.GetHeader("Authorization"),
		}, "ok")
	})
	group.GET("/product-users", func(ctx *gin.Context) {
		httpx.Success(ctx, map[string]any{
			"productKey": ctx.GetHeader("X-Product-Key"),
		}, "ok")
	})
	group.GET("/secret", func(ctx *gin.Context) {
		httpx.Failure(ctx, http.StatusForbidden, "FORBIDDEN", "无权执行该操作")
	})
	group.POST("/batch/query", adminv1.NewBatchQueryHandler(engine))

	payload := map[string]any{
		"requests": []map[string]any{
			{"key": "products", "path": "/admin/v1/products", "query": map[string]string{"status": "3", "page": "2"}},
			{"key": "users", "path": "/admin/v1/product-users", "headers": map[string]string{"X-Product-Key": "test"}},
			{"key": "denied", "path": "/admin/v1/secret"},
			{"key": "recursion", "path": "/admin/v1/batch/query"},
			{"key": "outside", "path": "/api/v1/users/1"},
		},
	}
	body, _ := json.Marshal(payload)
	req := httptest.NewRequest(http.MethodPost, "/admin/v1/batch/query", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer demo-token")
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d body=%s", rec.Code, rec.Body.String())
	}

	var resp struct {
		Code string `json:"code"`
		Data struct {
			Results map[string]struct {
				Status  int             `json:"status"`
				Code    string          `json:"code"`
				Message string          `json:"message"`
				Data    json.RawMessage `json:"data"`
			} `json:"results"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if resp.Data.Results["products"].Status != http.StatusOK || !bytes.Contains(resp.Data.Results["products"].Data, []byte(`"page":"2"`)) {
		t.Fatalf("unexpected products sub result: %+v", resp.Data.Results["products"])
	}
	if resp.Data.Results["users"].Status != http.StatusOK || !bytes.Contains(resp.Data.Results["users"].Data, []byte(`"productKey":"test"`)) {
		t.Fatalf("unexpected users sub result: %+v", resp.Data.Results["users"])
	}
	if resp.Data.Results["denied"].Status != http.StatusForbidden || resp.Data.Results["denied"].Code != "FORBIDDEN" {
		t.Fatalf("expected 403 FORBIDDEN isolation, got %+v", resp.Data.Results["denied"])
	}
	if resp.Data.Results["recursion"].Status != http.StatusBadRequest || resp.Data.Results["recursion"].Code != "BATCH_RECURSION_FORBIDDEN" {
		t.Fatalf("expected recursion blocked, got %+v", resp.Data.Results["recursion"])
	}
	if resp.Data.Results["outside"].Status != http.StatusBadRequest || resp.Data.Results["outside"].Code != "BATCH_PATH_FORBIDDEN" {
		t.Fatalf("expected outside prefix blocked, got %+v", resp.Data.Results["outside"])
	}
}

func TestAPIBatchQueryLocksProductKeyAndEnforcesLimit(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	group := engine.Group("/api/v1")
	group.GET("/users/:id", func(ctx *gin.Context) {
		httpx.Success(ctx, map[string]any{
			"id":         ctx.Param("id"),
			"productKey": ctx.GetHeader("X-Product-Key"),
		}, "ok")
	})
	group.POST("/batch/query", apiv1.NewBatchQueryHandler(engine))

	// 1. 验证用户端禁止子项覆盖 X-Product-Key（必须锁定外层产品标识）
	payload := map[string]any{
		"requests": []map[string]any{
			{"key": "u1", "path": "/api/v1/users/9", "headers": map[string]string{"X-Product-Key": "other_prod"}},
		},
	}
	body, _ := json.Marshal(payload)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/batch/query", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Product-Key", "test")
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK || !bytes.Contains(rec.Body.Bytes(), []byte(`"productKey":"test"`)) {
		t.Fatalf("expected outer X-Product-Key locked to test, got code=%d body=%s", rec.Code, rec.Body.String())
	}

	// 2. 验证超过 10 个子请求返回 400 BATCH_LIMIT_EXCEEDED
	tooMany := make([]map[string]any, 11)
	for i := range tooMany {
		tooMany[i] = map[string]any{"key": "k" + string(rune('a'+i)), "path": "/api/v1/users/1"}
	}
	bodyOver, _ := json.Marshal(map[string]any{"requests": tooMany})
	reqOver := httptest.NewRequest(http.MethodPost, "/api/v1/batch/query", bytes.NewReader(bodyOver))
	reqOver.Header.Set("Content-Type", "application/json")
	reqOver.Header.Set("X-Product-Key", "test")
	recOver := httptest.NewRecorder()
	engine.ServeHTTP(recOver, reqOver)

	if recOver.Code != http.StatusBadRequest || !bytes.Contains(recOver.Body.Bytes(), []byte("BATCH_LIMIT_EXCEEDED")) {
		t.Fatalf("expected 400 BATCH_LIMIT_EXCEEDED, got code=%d body=%s", recOver.Code, recOver.Body.String())
	}
}

func TestBatchQueryReusesVerifiedPrincipalOnceWhileEnforcingPerRouteAuth(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()

	var authDBLookups int32
	authenticate := func(ctx *gin.Context) {
		authHeader := ctx.GetHeader("Authorization")
		if cached, ok := httpx.VerifiedPrincipal(ctx.Request.Context(), authHeader); ok {
			ctx.Set("admin_principal", cached)
			ctx.Next()
			return
		}
		atomic.AddInt32(&authDBLookups, 1)
		ctx.Set("admin_principal", map[string]bool{"system.product.read": true})
		ctx.Next()
	}
	authorize := func(perm string) gin.HandlerFunc {
		return func(ctx *gin.Context) {
			val, _ := ctx.Get("admin_principal")
			perms, _ := val.(map[string]bool)
			if !perms[perm] {
				httpx.Failure(ctx, http.StatusForbidden, "FORBIDDEN", "无权访问 "+perm)
				ctx.Abort()
				return
			}
			ctx.Next()
		}
	}

	group := engine.Group("/admin/v1")
	group.Use(authenticate)
	group.POST("/batch/query", adminv1.NewBatchQueryHandler(engine))
	group.GET("/allowed", authorize("system.product.read"), func(ctx *gin.Context) {
		httpx.Success(ctx, map[string]any{"isSub": httpx.IsBatchSubRequest(ctx.Request.Context())}, "ok")
	})
	group.GET("/forbidden", authorize("system.admin.read"), func(ctx *gin.Context) {
		httpx.Success(ctx, map[string]any{"ok": true}, "ok")
	})

	body, _ := json.Marshal(map[string]any{
		"requests": []map[string]any{
			{"key": "a1", "path": "/admin/v1/allowed"},
			{"key": "a2", "path": "/admin/v1/allowed"},
			{"key": "f1", "path": "/admin/v1/forbidden"},
		},
	})
	req := httptest.NewRequest(http.MethodPost, "/admin/v1/batch/query", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer same-session-token")
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d body=%s", rec.Code, rec.Body.String())
	}
	if got := atomic.LoadInt32(&authDBLookups); got != 1 {
		t.Fatalf("expected exactly 1 DB session lookup for outer + 3 sub-requests, got %d", got)
	}
	if !bytes.Contains(rec.Body.Bytes(), []byte(`"isSub":true`)) {
		t.Fatalf("expected sub-request marked with batch_sub=true, body=%s", rec.Body.String())
	}
	if !bytes.Contains(rec.Body.Bytes(), []byte(`"FORBIDDEN"`)) {
		t.Fatalf("expected per-route authorize to reject unauthorized sub-route, body=%s", rec.Body.String())
	}
}
