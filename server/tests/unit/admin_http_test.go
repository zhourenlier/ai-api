package unit

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"project.com/pkg/httpx"
	v1 "project.com/services/admin/api/v1"
	"project.com/services/admin/model"
)

type fakeAdminService struct {
	create func(context.Context, model.AdminInput) (*model.Admin, error)
}

func (fakeAdminService) List(context.Context, string, *int, model.Page) ([]model.Admin, int, error) {
	return nil, 0, nil
}
func (fakeAdminService) Get(context.Context, int) (*model.Admin, error) { return nil, nil }
func (service fakeAdminService) Create(ctx context.Context, input model.AdminInput) (*model.Admin, error) {
	return service.create(ctx, input)
}
func (fakeAdminService) Update(context.Context, int, model.AdminInput) (*model.Admin, error) {
	return nil, nil
}
func (fakeAdminService) Delete(context.Context, int) error                { return nil }
func (fakeAdminService) ResetPassword(context.Context, int, string) error { return nil }
func (fakeAdminService) ResetTOTP(context.Context, int) error             { return nil }
func (fakeAdminService) Unlock(context.Context, int) error                { return nil }

func TestAdminCreateMapsConflictAndPreservesEnvelope(t *testing.T) {
	gin.SetMode(gin.TestMode)
	server := v1.NewAdminServer(fakeAdminService{create: func(context.Context, model.AdminInput) (*model.Admin, error) {
		return nil, model.NewError(model.ErrorConflict, "ADMIN_EXISTS", "管理员用户名已存在")
	}})
	router := requestIDRouter()
	router.POST("/admins", server.Create)
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/admins", bytes.NewBufferString(`{"username":"admin","displayName":"Admin","password":"123456789012","status":1,"groupIds":[]}`))
	request.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(response, request)
	if response.Code != http.StatusConflict {
		t.Fatalf("status = %d body=%s", response.Code, response.Body.String())
	}
	var body httpx.Response
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Code != "ADMIN_EXISTS" || body.RequestID != "test-request" || body.Data != nil {
		t.Fatalf("unexpected response: %+v", body)
	}
}

func TestAdminCreateResponseNeverExposesPasswordHash(t *testing.T) {
	gin.SetMode(gin.TestMode)
	server := v1.NewAdminServer(fakeAdminService{create: func(_ context.Context, input model.AdminInput) (*model.Admin, error) {
		return &model.Admin{ID: 7, Username: input.Username, DisplayName: input.DisplayName, PasswordHash: "secret-hash", Status: input.Status, CreatedAt: time.Unix(1, 0)}, nil
	}})
	router := requestIDRouter()
	router.POST("/admins", server.Create)
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/admins", bytes.NewBufferString(`{"username":"admin","displayName":"Admin","password":"123456789012","status":1,"groupIds":[]}`))
	request.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", response.Code, response.Body.String())
	}
	if bytes.Contains(response.Body.Bytes(), []byte("secret-hash")) || bytes.Contains(response.Body.Bytes(), []byte("password")) {
		t.Fatalf("sensitive field leaked: %s", response.Body.String())
	}
}

func TestAdminCreateRejectsInvalidJSONBeforeUsecase(t *testing.T) {
	called := false
	server := v1.NewAdminServer(fakeAdminService{create: func(context.Context, model.AdminInput) (*model.Admin, error) {
		called = true
		return nil, nil
	}})
	router := requestIDRouter()
	router.POST("/admins", server.Create)
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/admins", bytes.NewBufferString(`{"username":`))
	request.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(response, request)
	if response.Code != http.StatusBadRequest || called {
		t.Fatalf("status=%d called=%v", response.Code, called)
	}
}

func requestIDRouter() *gin.Engine {
	router := gin.New()
	router.Use(func(ctx *gin.Context) {
		ctx.Set(httpx.RequestIDKey, "test-request")
		ctx.Next()
	})
	return router
}
