package api

import (
	"github.com/gin-gonic/gin"
	"project.com/pkg/httpx"
	v1 "project.com/services/admin/api/v1"
	"project.com/services/common"
)

// RegisterRoutes 按 OpenAPI 注册管理端路由，并分离认证与权限校验中间件。
func RegisterRoutes(router *gin.Engine, health *common.Health, servers *v1.Servers, authenticate gin.HandlerFunc, authorize func(string) gin.HandlerFunc, audit func(string, string, string) gin.HandlerFunc) {
	healthHandler := func(ctx *gin.Context) {
		httpx.Success(ctx, struct {
			Service string `json:"service"`
		}{Service: health.Service()}, "service is healthy")
	}
	router.GET("/health", healthHandler)
	router.GET("/admin/v1/health", healthHandler)

	base := router.Group("/admin/v1")
	base.POST("/auth/login", servers.Auth.Login)
	authenticated := base.Group("")
	authenticated.Use(authenticate)
	authenticated.POST("/auth/logout", servers.Auth.Logout)
	authenticated.GET("/auth/me", servers.Auth.Me)
	authenticated.GET("/permissions", authorize("system.permission.read"), servers.Permission.List)
	authenticated.GET("/admins", authorize("system.admin.read"), servers.Admin.List)
	authenticated.POST("/admins", audit("system.admin.create", "admin.create", "admin"), authorize("system.admin.create"), servers.Admin.Create)
	authenticated.GET("/admins/:id", authorize("system.admin.read"), servers.Admin.Get)
	authenticated.PATCH("/admins/:id", audit("system.admin.update", "admin.update", "admin"), authorize("system.admin.update"), servers.Admin.Update)
	authenticated.DELETE("/admins/:id", audit("system.admin.delete", "admin.delete", "admin"), authorize("system.admin.delete"), servers.Admin.Delete)
	authenticated.POST("/admins/:id/reset-password", audit("system.admin.update", "admin.reset-password", "admin"), authorize("system.admin.update"), servers.Admin.ResetPassword)
	authenticated.GET("/admin-groups", authorize("system.admin-group.read"), servers.AdminGroup.List)
	authenticated.POST("/admin-groups", audit("system.admin-group.create", "admin-group.create", "admin_group"), authorize("system.admin-group.create"), servers.AdminGroup.Create)
	authenticated.PATCH("/admin-groups/:id", audit("system.admin-group.update", "admin-group.update", "admin_group"), authorize("system.admin-group.update"), servers.AdminGroup.Update)
	authenticated.DELETE("/admin-groups/:id", audit("system.admin-group.delete", "admin-group.delete", "admin_group"), authorize("system.admin-group.delete"), servers.AdminGroup.Delete)
	authenticated.GET("/operation-logs", authorize("system.audit-log.read"), servers.AuditLog.ListOperations)
	authenticated.GET("/operation-logs/:id", authorize("system.audit-log.read"), servers.AuditLog.GetOperation)
	authenticated.GET("/login-logs", authorize("system.audit-log.read"), servers.AuditLog.ListLogins)
}
