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
	"project.com/pkg/cryptox"
	"project.com/pkg/httpmw"
	"project.com/pkg/logging"
	"project.com/pkg/messaging"
	"project.com/pkg/oauthx"
	"project.com/pkg/observability"
	"project.com/pkg/paygateway"
	"project.com/pkg/paygateway/alipay"
	"project.com/pkg/paygateway/wechat"
	"project.com/pkg/redisx"
	v1 "project.com/services/admin/api/v1"
	admincommerce "project.com/services/admin/api/v1/commerce"
	"project.com/services/admin/internal/biz"
	commercebiz "project.com/services/admin/internal/biz/commerce"
	"project.com/services/admin/internal/repository"
	commercerepo "project.com/services/admin/internal/repository/commerce"
	appserver "project.com/services/admin/internal/server"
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
		commercerepo.ProviderSet,
		logging.New,
		provideMetrics,
		redisx.ProviderSet,
		oauthx.ProviderSet,
		providePayGatewayRegistry,
		providePaySecretCipher,
		auth.New,
		provideCryptoCipher,
		provideProductDBManager,
		httpmw.NewCachedProductResolver,
		provideCacheInvalidator,
		httpmw.ProviderSet,
		biz.ProviderSet,
		commercebiz.ProviderSet,
		v1.ProviderSet,
		wire.Bind(new(httpmw.ProductLookup), new(*httpbridge.MasterLookupAdapter)),
		wire.Bind(new(biz.ProductEventPublisher), new(*messaging.Publisher)),
		wire.Bind(new(commercebiz.EventPublisher), new(*messaging.Publisher)),
		wire.Bind(new(v1.AuthService), new(*biz.AuthUsecase)),
		wire.Bind(new(v1.AdminService), new(*biz.AdminUsecase)),
		wire.Bind(new(v1.AdminGroupService), new(*biz.AdminGroupUsecase)),
		wire.Bind(new(v1.PermissionService), new(*biz.PermissionUsecase)),
		wire.Bind(new(v1.AuditLogService), new(*biz.AuditLogUsecase)),
		wire.Bind(new(v1.ProductService), new(*biz.ProductUsecase)),
		wire.Bind(new(v1.MaintenanceNoticeService), new(*biz.MaintenanceNoticeUsecase)),
		wire.Bind(new(v1.ProductUserService), new(*biz.ProductUserUsecase)),
		wire.Bind(new(v1.ProductSettingService), new(*biz.ProductSettingUsecase)),
		wire.Bind(new(v1.SourceService), new(*biz.SourceUsecase)),
		wire.Bind(new(v1.OAuthAppService), new(*biz.OAuthAppUsecase)),
		wire.Bind(new(v1.PlanService), new(*biz.PlanUsecase)),
		wire.Bind(new(v1.SMSService), new(*biz.SMSUsecase)),
		wire.Bind(new(v1.DashboardService), new(*biz.DashboardUsecase)),
		wire.Bind(new(admincommerce.CouponService), new(*commercebiz.CouponUsecase)),
		wire.Bind(new(admincommerce.MembershipService), new(*commercebiz.MembershipUsecase)),
		wire.Bind(new(admincommerce.OrderService), new(*commercebiz.OrderUsecase)),
		wire.Bind(new(admincommerce.PaymentAccountService), new(*commercebiz.PaymentAccountUsecase)),
		wire.Bind(new(admincommerce.PointService), new(*commercebiz.PointUsecase)),
		appserver.ProviderSet,
		app.NewHTTPApplication,
	))
}

// provideMetrics 创建 Prometheus 指标实例并自动注册主库连接池统计采集器。
func provideMetrics(master *data.Data) *observability.Metrics {
	m := observability.NewMetrics()
	if master != nil {
		m.RegisterDBStats("master", master.SQLDB())
	}
	return m
}

// provideAdminConfig 加载配置、校验安全配置并将服务标识与监听端口切换为管理端配置。
func provideAdminConfig() (*conf.Configs, error) {
	config := conf.NewConfig()
	config.Server.Service = "admin"
	if config.Admin.Http.Port != 0 {
		config.Server.Http = config.Admin.Http
	}
	if err := config.ValidateSecurityConfigs(); err != nil {
		return nil, err
	}
	return config, nil
}

// provideCryptoCipher 按全局加密配置加载 RSA 私钥供管理端加解密调试接口使用；未配私钥时返回 nil。
func provideCryptoCipher(config *conf.Configs) (*cryptox.Cipher, error) {
	if config.Crypto.PrivateKeyFile == "" {
		return nil, nil
	}
	return cryptox.NewFromPrivateKeyFile(config.Crypto.PrivateKeyFile)
}

// providePayGatewayRegistry 注册管理端支持的支付与退款通道策略（含优惠券免付、支付宝与微信 APIv3 驱动，非生产环境支持联调桩地址）。
func providePayGatewayRegistry(config *conf.Configs) *paygateway.Registry {
	wxBase := ""
	if config != nil {
		wxBase = config.Payment.EffectiveWechatAPIBase(config.Server.Env)
	}
	return paygateway.NewRegistry(paygateway.NewCouponFreeGateway(), alipay.NewGateway(), wechat.NewGatewayWithBaseURL(wxBase))
}

// providePaySecretCipher 基于全局 OAuth/JWT 主密钥构造支付账号凭证 AES-256-GCM 加解密器。
func providePaySecretCipher(config *conf.Configs) *paygateway.SecretCipher {
	secret := config.OAuth.SecretKey
	if secret == "" {
		secret = config.JwtAuth.Key
	}
	return paygateway.NewSecretCipher(secret)
}

// provideProductDBManager 创建管理端多产品连接池管理器、挂载 Redis 共享缓存并注册进程退出清理回调。
func provideProductDBManager(config *conf.Configs, lookup *httpbridge.MasterLookupAdapter, cache *redisx.Cache, metrics *observability.Metrics) (*productdata.ProductDBManager, func()) {
	manager := productdata.NewProductDBManager(config.Data.Product, lookup, metrics).SetCache(cache)
	return manager, func() { _ = manager.Close() }
}

type adminCacheInvalidator struct {
	manager  *productdata.ProductDBManager
	resolver *httpmw.ProductResolverMiddleware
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
func provideCacheInvalidator(manager *productdata.ProductDBManager, resolver *httpmw.ProductResolverMiddleware) biz.ProductCacheInvalidator {
	return &adminCacheInvalidator{manager: manager, resolver: resolver}
}
