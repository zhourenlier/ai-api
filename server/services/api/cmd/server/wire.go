//go:build wireinject

package main

import (
	"github.com/google/wire"
	"project.com/conf"
	"project.com/data/bridge"
	"project.com/data/bridge/httpbridge"
	defaultdata "project.com/data/default"
	productdata "project.com/data/product"
	"project.com/pkg/app"
	"project.com/pkg/auth"
	"project.com/pkg/logging"
	"project.com/pkg/messaging"
	"project.com/pkg/observability"
	"project.com/pkg/redisx"
	v1 "project.com/services/api/api/v1"
	"project.com/services/api/internal/biz"
	"project.com/services/api/internal/repository"
	appserver "project.com/services/api/internal/server"
	"project.com/services/common"
)

// wireApp 使用 Google Wire 装配用户端 HTTP 服务的全部依赖与退出清理链。
func wireApp() (*app.HTTPApplication, func(), error) {
	panic(wire.Build(
		provideAPIConfig,
		defaultdata.ProviderSet,
		bridge.ProviderSet,
		httpbridge.ProviderSet,
		repository.ProviderSet,
		logging.New,
		observability.NewMetrics,
		redisx.ProviderSet,
		auth.New,
		provideProductDBManager,
		common.NewCachedProductResolver,
		common.NewCachedProductMaintenance,
		common.NewOptionalUserAuthMiddleware,
		common.NewDeviceResolverMiddleware,
		common.ProviderSet,
		biz.ProviderSet,
		v1.ProviderSet,
		wire.Bind(new(common.ProductLookup), new(*httpbridge.MasterLookupAdapter)),
		wire.Bind(new(common.MaintenanceLookup), new(*httpbridge.MasterLookupAdapter)),
		wire.Bind(new(biz.UserTokenIssuer), new(*auth.Verifier)),
		wire.Bind(new(biz.UserEventPublisher), new(*messaging.Publisher)),
		wire.Bind(new(biz.SourceEventPublisher), new(*messaging.Publisher)),
		wire.Bind(new(v1.UserService), new(*biz.UserUsecase)),
		wire.Bind(new(v1.EventService), new(*biz.EventUsecase)),
		appserver.ProviderSet,
		app.NewHTTPApplication,
	))
}

// provideAPIConfig 加载配置并将服务标识固定为 api。
func provideAPIConfig() *conf.Configs {
	config := conf.NewConfig()
	config.Server.Service = "api"
	return config
}

// provideProductDBManager 创建用户端多产品连接池管理器、挂载 Redis 共享缓存并注册进程退出清理回调。
func provideProductDBManager(config *conf.Configs, lookup *httpbridge.MasterLookupAdapter, cache *redisx.Cache, metrics *observability.Metrics) (*productdata.ProductDBManager, func()) {
	manager := productdata.NewProductDBManager(config.Data.Product, lookup, metrics).SetCache(cache)
	return manager, func() { _ = manager.Close() }
}
