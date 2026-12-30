package unit

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"project.com/pkg/httpx"
	"project.com/services/admin/api/v1/httpkit"
	adminmodel "project.com/services/admin/model"
	apiv1 "project.com/services/api/api/v1"
	apimodel "project.com/services/api/model"
)

func TestHTTPXTooManyRequestsWritesEnvelopeAndRetryAfter(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Set(httpx.RequestIDKey, "req-429-test")

	httpx.TooManyRequests(ctx, "RATE_LIMITED", "请求过于频繁，请稍后重试", 30)

	if recorder.Code != http.StatusTooManyRequests {
		t.Fatalf("expected status 429, got %d", recorder.Code)
	}
	if got := recorder.Header().Get("Retry-After"); got != "30" {
		t.Fatalf("expected Retry-After=30, got %q", got)
	}
	var body httpx.Response
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal body: %v", err)
	}
	if body.Code != "RATE_LIMITED" || body.RequestID != "req-429-test" {
		t.Fatalf("unexpected envelope: %+v", body)
	}
}

func TestAdminWriteErrorMapsRateLimitedTo429(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Set(httpx.RequestIDKey, "req-admin-429")

	httpkit.WriteError(ctx, adminmodel.NewError(adminmodel.ErrorRateLimited, "RATE_LIMITED", "触发限流"))

	if recorder.Code != http.StatusTooManyRequests {
		t.Fatalf("expected status 429, got %d", recorder.Code)
	}
	var body httpx.Response
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal body: %v", err)
	}
	if body.Code != "RATE_LIMITED" || body.RequestID != "req-admin-429" {
		t.Fatalf("unexpected envelope: %+v", body)
	}
}

func TestAPIWriteErrorMapsRateLimitedTo429(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Set(httpx.RequestIDKey, "req-api-429")

	apiv1.WriteError(ctx, apimodel.NewError(apimodel.ErrorRateLimited, "QUOTA_EXCEEDED", "今日配额已用尽"))

	if recorder.Code != http.StatusTooManyRequests {
		t.Fatalf("expected status 429, got %d", recorder.Code)
	}
	var body httpx.Response
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal body: %v", err)
	}
	if body.Code != "QUOTA_EXCEEDED" || body.RequestID != "req-api-429" {
		t.Fatalf("unexpected envelope: %+v", body)
	}
}
