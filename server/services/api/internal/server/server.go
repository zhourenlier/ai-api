package server

import (
	"github.com/gin-gonic/gin"
	"project.com/conf"
	api "project.com/services/api/api"
	"project.com/services/common"
)

// New owns the user API Gin engine and shared middleware mounting.
// New 创建用户端 Gin engine 并挂载公共 HTTP 能力。
func New(config *conf.Configs, health *common.Health, middleware *common.Middleware) *gin.Engine {
	engine := gin.New()
	engine.Use(middleware.Common()...)
	api.RegisterRoutes(engine, health)
	return engine
}
