package server

import (
	"github.com/gin-gonic/gin"
	"project.com/conf"
	adminapi "project.com/services/admin/api"
	v1 "project.com/services/admin/api/v1"
	"project.com/services/common"
)

// New owns the admin Gin engine and service-level middleware mounting only.
// New 创建管理端 Gin engine，并按顺序挂载公共、认证与路由能力。
func New(config *conf.Configs, health *common.Health, middleware *common.Middleware, servers *v1.Servers, auth *AuthMiddleware) *gin.Engine {
	engine := gin.New()
	engine.Use(middleware.Common()...)
	engine.Use(middleware.Audit())
	adminapi.RegisterRoutes(engine, health, servers, auth.Authenticate(), auth.Authorize, auth.Audit)
	return engine
}
