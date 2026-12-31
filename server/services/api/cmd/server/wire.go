//go:build wireinject

package main

import (
	"context"
	"log/slog"
	"time"

	"github.com/google/wire"
	"project.com/conf"
	"project.com/data/bridge"
	"project.com/data/bridge/httpbridge"
	defaultdata "project.com/data/default"
	productdata "project.com/data/product"
	"project.com/pkg/app"
	"project.com/pkg/auth"
	"project.com/pkg/captcha"
	"project.com/pkg/cryptox"
	"project.com/pkg/httpmw"
	"project.com/pkg/internalauth"
	"project.com/pkg/logging"
	"project.com/pkg/messaging"
	"project.com/pkg/oauthx"
	"project.com/pkg/observability"
	"project.com/pkg/paygateway"
	"project.com/pkg/paygateway/alipay"
	"project.com/pkg/paygateway/wechat"
	"project.com/pkg/redisx"
	"project.com/pkg/storage"
	v1 "project.com/services/api/api/v1"
	"project.com/services/api/internal/biz"
	commercebiz "project.com/services/api/internal/biz/commerce"
	"project.com/services/api/internal/repository"
	appserver "project.com/services/api/internal/server"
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
		provideMetrics,
		redisx.ProviderSet,
		oauthx.ProviderSet,
		providePayGatewayRegistry,
		providePaySecretCipher,
		providePayTokenCodec,
		storage.ProviderSet,
		captcha.ProviderSet,
		auth.New,
		provideInternalVerifier,
		provideCryptoCipher,
		provideCryptoTransport,
		provideProductDBManager,
		httpmw.NewCachedProductResolver,
		httpmw.NewCachedProductMaintenance,
		provideOptionalUserAuth,
		httpmw.NewDeviceResolverMiddleware,
		httpmw.NewRateLimitMiddleware,
		httpmw.ProviderSet,
		biz.ProviderSet,
		commercebiz.ProviderSet,
		v1.ProviderSet,
		wire.Bind(new(httpmw.ProductLookup), new(*httpbridge.MasterLookupAdapter)),
		wire.Bind(new(httpmw.MaintenanceLookup), new(*httpbridge.MasterLookupAdapter)),
		wire.Bind(new(biz.UserTokenIssuer), new(*auth.Verifier)),
		wire.Bind(new(biz.UserEventPublisher), new(*messaging.Publisher)),
		wire.Bind(new(biz.SMSEventPublisher), new(*messaging.Publisher)),
		wire.Bind(new(biz.SMSCodeStore), new(*redisx.SMSStore)),
		wire.Bind(new(biz.EmailEventPublisher), new(*messaging.Publisher)),
		wire.Bind(new(biz.EmailCodeStore), new(*redisx.EmailStore)),
		wire.Bind(new(biz.SlideCaptchaGenerator), new(*captcha.SlideGenerator)),
		wire.Bind(new(biz.SlideCaptchaStore), new(*redisx.CaptchaStore)),
		wire.Bind(new(biz.OAuthStateStore), new(*redisx.OAuthStore)),
		wire.Bind(new(biz.SourceEventPublisher), new(*messaging.Publisher)),
		wire.Bind(new(commercebiz.OrderEventPublisher), new(*messaging.Publisher)),
		wire.Bind(new(v1.AuthConfigService), new(*biz.AuthConfigUsecase)),
		wire.Bind(new(v1.CaptchaService), new(*biz.CaptchaUsecase)),
		wire.Bind(new(v1.SmsService), new(*biz.SmsUsecase)),
		wire.Bind(new(v1.EmailService), new(*biz.EmailUsecase)),
		wire.Bind(new(v1.UserService), new(*biz.UserUsecase)),
		wire.Bind(new(v1.OAuthService), new(*biz.OAuthUsecase)),
		wire.Bind(new(v1.EventService), new(*biz.EventUsecase)),
		wire.Bind(new(v1.StorageService), new(*biz.StorageUsecase)),
		wire.Bind(new(v1.PlanService), new(*biz.PlanUsecase)),
		wire.Bind(new(v1.CouponService), new(*commercebiz.CouponUsecase)),
		wire.Bind(new(v1.MembershipService), new(*commercebiz.MembershipUsecase)),
		wire.Bind(new(v1.OrderService), new(*commercebiz.OrderUsecase)),
		wire.Bind(new(v1.PointService), new(*commercebiz.PointUsecase)),
		appserver.ProviderSet,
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

// provideAPIConfig 加载配置、校验安全配置并将服务标识固定为 api。
func provideAPIConfig() (*conf.Configs, error) {
	config := conf.NewConfig()
	config.Server.Service = "api"
	if err := config.ValidateSecurityConfigs(); err != nil {
		return nil, err
	}
	return config, nil
}

// provideInternalVerifier 按配置构建用户端 sysKey 内部鉴权验签器。
func provideInternalVerifier(config *conf.Configs) *internalauth.Verifier {
	clients := make([]internalauth.ClientConfig, 0, len(config.InternalAuth.Clients))
	for _, c := range config.InternalAuth.Clients {
		clients = append(clients, internalauth.ClientConfig{
			ClientID:        c.ClientID,
			Name:            c.Name,
			Status:          c.Status,
			Secrets:         c.Secrets,
			AllowedProducts: c.AllowedProducts,
			IPWhitelist:     c.IPWhitelist,
			EncryptRequired: c.EncryptRequired,
		})
	}
	return internalauth.NewVerifier(internalauth.Config{
		Enabled:      config.InternalAuth.Enabled,
		MaxTTL:       config.InternalAuth.MaxTTL,
		ClockSkew:    config.InternalAuth.ClockSkew,
		DeniedRoutes: config.InternalAuth.DeniedRoutes,
		Clients:      clients,
	})
}

// provideCryptoCipher 按全局加密配置加载 RSA 私钥；当模式为 off 且未配私钥时返回 nil。
func provideCryptoCipher(config *conf.Configs) (*cryptox.Cipher, error) {
	if config.Crypto.PrivateKeyFile == "" {
		return nil, nil
	}
	return cryptox.NewFromPrivateKeyFile(config.Crypto.PrivateKeyFile)
}

// provideCryptoTransport 创建用户端全局请求解密与响应 data 加密中间件。
func provideCryptoTransport(config *conf.Configs, cipher *cryptox.Cipher) *httpmw.CryptoTransportMiddleware {
	return httpmw.NewCryptoTransportMiddleware(config.Crypto.NormalizedMode(), cipher)
}

// provideProductDBManager 创建用户端多产品连接池管理器、挂载 Redis 共享缓存并注册进程退出清理回调。
func provideProductDBManager(config *conf.Configs, lookup *httpbridge.MasterLookupAdapter, cache *redisx.Cache, metrics *observability.Metrics) (*productdata.ProductDBManager, func()) {
	manager := productdata.NewProductDBManager(config.Data.Product, lookup, metrics).SetCache(cache)
	return manager, func() { _ = manager.Close() }
}

// provideOptionalUserAuth 创建客户端可选鉴权中间件并注入只读在线会话状态加载器、内部 sysKey 验签器与日活打点器。
func provideOptionalUserAuth(
	config *conf.Configs,
	verifier *auth.Verifier,
	internalVerifier *internalauth.Verifier,
	loader httpmw.UserAuthStateLoader,
	dauStore *redisx.DAUStore,
	logger *slog.Logger,
	metrics *observability.Metrics,
) *httpmw.OptionalUserAuthMiddleware {
	loc := config.Analytics.Location()
	return httpmw.NewOptionalUserAuthMiddleware(verifier, logger, metrics).
		SetStateLoader(loader).
		SetInternalVerifier(internalVerifier).
		SetDAURecorder(func(ctx context.Context, productID, userID int) {
			dauStore.RecordActiveUser(ctx, productID, time.Now().In(loc).Format("2006-01-02"), userID)
		})
}

// providePayGatewayRegistry 注册用户端支持的支付通道策略（含优惠券免付、支付宝与微信 APIv3 驱动，非生产环境支持联调桩地址）。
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

// providePayTokenCodec 基于全局 JWT 主密钥构造公共收银台免登录订单令牌编解码器。
func providePayTokenCodec(config *conf.Configs) *paygateway.PayTokenCodec {
	secret := config.OAuth.SecretKey
	if secret == "" {
		secret = config.JwtAuth.Key
	}
	return paygateway.NewPayTokenCodec(secret)
}
