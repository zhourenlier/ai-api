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
	"project.com/pkg/httpmw"
	"project.com/pkg/logging"
	"project.com/pkg/messaging"
	"project.com/pkg/observability"
	"project.com/pkg/paygateway"
	"project.com/pkg/paygateway/alipay"
	"project.com/pkg/paygateway/wechat"
	"project.com/pkg/redisx"
	v1 "project.com/services/common/api/v1"
	"project.com/services/common/internal/biz"
	"project.com/services/common/internal/repository"
	commonserver "project.com/services/common/internal/server"
)

// wireApp 使用 Google Wire 装配公共网关服务的全部依赖与退出清理链。
func wireApp() (*app.HTTPApplication, func(), error) {
	panic(wire.Build(
		provideCommonConfig,
		defaultdata.ProviderSet,
		bridge.ProviderSet,
		httpbridge.ProviderSet,
		logging.New,
		provideMetrics,
		redisx.ProviderSet,
		providePayGatewayRegistry,
		providePaySecretCipher,
		providePayTokenCodec,
		provideProductDBManager,
		httpmw.ProviderSet,
		repository.ProviderSet,
		biz.ProviderSet,
		v1.ProviderSet,
		wire.Bind(new(biz.EventPublisher), new(*messaging.Publisher)),
		wire.Bind(new(v1.WebhookService), new(*biz.WebhookUsecase)),
		commonserver.ProviderSet,
		app.NewHTTPApplication,
	))
}

// provideMetrics 创建 Prometheus 指标实例并自动注册主库连接池统计采集器。
func provideMetrics(master *defaultdata.Data) *observability.Metrics {
	m := observability.NewMetrics()
	if master != nil {
		m.RegisterDBStats("master", master.SQLDB())
	}
	return m
}

// provideCommonConfig 加载配置、校验安全配置并将监听地址切换为 common.http（默认 :8002）。
func provideCommonConfig() (*conf.Configs, error) {
	config := conf.NewConfig()
	config.Server.Service = "common"
	if config.Common.Http.Host != "" {
		config.Server.Http.Host = config.Common.Http.Host
	}
	if config.Common.Http.Port > 0 {
		config.Server.Http.Port = config.Common.Http.Port
	}
	if config.Common.Http.Mode != "" {
		config.Server.Http.Mode = config.Common.Http.Mode
	}
	if err := config.ValidateSecurityConfigs(); err != nil {
		return nil, err
	}
	return config, nil
}

// provideProductDBManager 创建产品子库连接池管理器、挂载 Redis 共享缓存并注册优雅关闭回调。
func provideProductDBManager(
	config *conf.Configs,
	lookup *httpbridge.MasterLookupAdapter,
	cache *redisx.Cache,
	metrics *observability.Metrics,
) (*productdata.ProductDBManager, func()) {
	manager := productdata.NewProductDBManager(config.Data.Product, lookup, metrics).SetCache(cache)
	return manager, func() {
		_ = manager.Close()
	}
}

// providePayGatewayRegistry 注册公共网关服务支持的支付回调验签通道（含支付宝与微信 APIv3 驱动，非生产环境支持联调桩地址）。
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

// providePayTokenCodec 基于全局 OAuth/JWT 主密钥构造公共收银台免登令牌与 OAuth state 签名校验器。
func providePayTokenCodec(config *conf.Configs) *paygateway.PayTokenCodec {
	secret := config.OAuth.SecretKey
	if secret == "" {
		secret = config.JwtAuth.Key
	}
	return paygateway.NewPayTokenCodec(secret)
}
