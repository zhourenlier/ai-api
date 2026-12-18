//go:build wireinject

package main

import (
	"github.com/google/wire"
	"project.com/conf"
	"project.com/data/bridge"
	"project.com/data/bridge/httpbridge"
	data "project.com/data/default"
	"project.com/data/default/operate"
	productdata "project.com/data/product"
	"project.com/pkg/app"
	"project.com/pkg/auth"
	"project.com/pkg/logging"
	"project.com/pkg/messaging"
	"project.com/pkg/observability"
	"project.com/pkg/redisx"
	v1 "project.com/services/admin/api/v1"
	"project.com/services/admin/internal/biz"
	"project.com/services/admin/internal/repository"
	appserver "project.com/services/admin/internal/server"
	"project.com/services/common"
)

// wireApp 使用 Google Wire 装配管理端 HTTP 服务的全部依赖与退出清理链。
func wireApp() (*app.HTTPApplication, func(), error) {
	panic(wire.Build(
		provideAdminConfig,
		data.ProviderSet,
		operate.ProviderSet,
		bridge.ProviderSet,
		httpbridge.ProviderSet,
		repository.ProviderSet,
		logging.New,
		observability.NewMetrics,
		redisx.ProviderSet,
		auth.New,
		provideProductDBManager,
		common.NewCachedProductResolver,
		provideCacheInvalidator,
		common.ProviderSet,
		biz.ProviderSet,
		v1.ProviderSet,
		wire.Bind(new(common.ProductLookup), new(*httpbridge.MasterLookupAdapter)),
		wire.Bind(new(biz.ProductEventPublisher), new(*messaging.Publisher)),
		wire.Bind(new(v1.AuthService), new(*biz.AuthUsecase)),
		wire.Bind(new(v1.AdminService), new(*biz.AdminUsecase)),
		wire.Bind(new(v1.AdminGroupService), new(*biz.AdminGroupUsecase)),
		wire.Bind(new(v1.PermissionService), new(*biz.PermissionUsecase)),
		wire.Bind(new(v1.AuditLogService), new(*biz.AuditLogUsecase)),
		wire.Bind(new(v1.ProductService), new(*biz.ProductUsecase)),
		wire.Bind(new(v1.MaintenanceNoticeService), new(*biz.MaintenanceNoticeUsecase)),
		wire.Bind(new(v1.ProductUserService), new(*biz.ProductUserUsecase)),
		wire.Bind(new(v1.SourceService), new(*biz.SourceUsecase)),
		appserver.ProviderSet,
		app.NewHTTPApplication,
	))
}

// provideAdminConfig 加载配置并将服务标识与监听端口切换为管理端配置。
func provideAdminConfig() *conf.Configs {
	config := conf.NewConfig()
	config.Server.Service = "admin"
	if config.Admin.Http.Port != 0 {
		config.Server.Http = config.Admin.Http
	}
	return config
}

// provideProductDBManager 创建管理端多产品连接池管理器、挂载 Redis 共享缓存并注册进程退出清理回调。
func provideProductDBManager(config *conf.Configs, lookup *httpbridge.MasterLookupAdapter, cache *redisx.Cache, metrics *observability.Metrics) (*productdata.ProductDBManager, func()) {
	manager := productdata.NewProductDBManager(config.Data.Product, lookup, metrics).SetCache(cache)
	return manager, func() { _ = manager.Close() }
}

type adminCacheInvalidator struct {
	manager  *productdata.ProductDBManager
	resolver *common.ProductResolverMiddleware
}

// EvictProduct 在产品停用或状态变更时同时驱逐连接池缓存与 X-Product-Key 解析缓存。
func (a *adminCacheInvalidator) EvictProduct(productID int, productKey string) {
	if a.manager != nil {
		a.manager.Evict(productID)
	}
	if a.resolver != nil {
		a.resolver.Invalidate(productKey)
	}
}

// provideCacheInvalidator 组合连接池驱逐器与元数据缓存失效器供产品用例使用。
func provideCacheInvalidator(manager *productdata.ProductDBManager, resolver *common.ProductResolverMiddleware) biz.ProductCacheInvalidator {
	return &adminCacheInvalidator{manager: manager, resolver: resolver}
}
