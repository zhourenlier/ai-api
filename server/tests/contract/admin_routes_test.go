package contract

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"project.com/conf"
	adminapi "project.com/services/admin/api"
	v1 "project.com/services/admin/api/v1"
	"project.com/services/common"
)

func TestAdminRoutesPreserveHealthAndProtectionBoundary(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	servers := &v1.Servers{
		Auth:              &v1.AuthServer{},
		Admin:             &v1.AdminServer{},
		AdminGroup:        &v1.AdminGroupServer{},
		Permission:        &v1.PermissionServer{},
		AuditLog:          &v1.AuditLogServer{},
		Product:           &v1.ProductServer{},
		MaintenanceNotice: &v1.MaintenanceNoticeServer{},
		ProductUser:       &v1.ProductUserServer{},
	}
	adminapi.RegisterRoutes(router, common.NewHealth(&conf.Configs{Server: conf.Server{Service: "admin"}}), servers, adminapi.RouteMiddlewares{
		Authenticate: func(ctx *gin.Context) {
			ctx.Status(http.StatusUnauthorized)
			ctx.Abort()
		},
		Authorize: func(string) gin.HandlerFunc {
			return func(ctx *gin.Context) { ctx.Status(http.StatusUnauthorized); ctx.Abort() }
		},
		Audit: func(string, string, string) gin.HandlerFunc {
			return func(ctx *gin.Context) { ctx.Next() }
		},
		ResolveProduct: func(ctx *gin.Context) { ctx.Next() },
	})

	health := httptest.NewRecorder()
	router.ServeHTTP(health, httptest.NewRequest(http.MethodGet, "/admin/v1/health", nil))
	if health.Code != http.StatusOK {
		t.Fatalf("health status = %d", health.Code)
	}

	protected := httptest.NewRecorder()
	router.ServeHTTP(protected, httptest.NewRequest(http.MethodGet, "/admin/v1/admins", nil))
	if protected.Code != http.StatusUnauthorized {
		t.Fatalf("protected status = %d", protected.Code)
	}
}

func TestAdminWriteAuditWrapsPermissionRejection(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	servers := &v1.Servers{
		Auth:              &v1.AuthServer{},
		Admin:             &v1.AdminServer{},
		AdminGroup:        &v1.AdminGroupServer{},
		Permission:        &v1.PermissionServer{},
		AuditLog:          &v1.AuditLogServer{},
		Product:           &v1.ProductServer{},
		MaintenanceNotice: &v1.MaintenanceNoticeServer{},
		ProductUser:       &v1.ProductUserServer{},
	}
	audited := false
	adminapi.RegisterRoutes(router, common.NewHealth(&conf.Configs{Server: conf.Server{Service: "admin"}}), servers, adminapi.RouteMiddlewares{
		Authenticate: func(ctx *gin.Context) {
			ctx.Next()
		},
		Authorize: func(string) gin.HandlerFunc {
			return func(ctx *gin.Context) { ctx.Status(http.StatusForbidden); ctx.Abort() }
		},
		Audit: func(string, string, string) gin.HandlerFunc {
			return func(ctx *gin.Context) {
				ctx.Next()
				audited = true
			}
		},
		ResolveProduct: func(ctx *gin.Context) { ctx.Next() },
	})

	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/admin/v1/admins", nil))
	if response.Code != http.StatusForbidden {
		t.Fatalf("status = %d", response.Code)
	}
	if !audited {
		t.Fatal("write audit middleware did not observe permission rejection")
	}
}
