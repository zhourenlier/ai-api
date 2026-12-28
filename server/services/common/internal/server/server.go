package server

import (
	"github.com/gin-gonic/gin"
	"project.com/conf"
	"project.com/pkg/httpmw"
	commonapi "project.com/services/common/api"
	v1 "project.com/services/common/api/v1"
)

// New 创建公共网关服务 Gin 引擎并注册轻量支付页与第三方 Webhook 路由。
func New(
	config *conf.Configs,
	health *httpmw.Health,
	middleware *httpmw.Middleware,
	servers *v1.Servers,
) *gin.Engine {
	_ = config
	engine := gin.New()
	engine.Use(middleware.Common()...)
	commonapi.RegisterRoutes(engine, health, servers)
	return engine
}
