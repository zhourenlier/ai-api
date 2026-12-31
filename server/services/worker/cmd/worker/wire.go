//go:build wireinject

package main

import (
	"log/slog"

	"github.com/google/wire"
	"project.com/conf"
	"project.com/data/bridge"
	defaultdata "project.com/data/default"
	productdata "project.com/data/product"
	"project.com/pkg/email"
	"project.com/pkg/logging"
	"project.com/pkg/messaging"
	"project.com/pkg/observability"
	"project.com/pkg/redisx"
	"project.com/pkg/sms"
	"project.com/services/worker/internal/worker"
)

// wireWorker 使用 Google Wire 装配 Worker 进程的全部基础设施、消费者、补发器、清理调度器与退出清理链。
func wireWorker(config *conf.Configs, opts worker.Options) (*worker.Application, func(), error) {
	panic(wire.Build(
		logging.New,
		observability.NewMetrics,
		defaultdata.ProviderSet,
		redisx.ProviderSet,
		provideSMSSender,
		provideEmailSender,
		bridge.NewOutboxStoreAdapter,
		bridge.NewProductMetaAdapter,
		messaging.New,
		provideProductDBManager,
		wire.Struct(new(worker.Deps), "*"),
		worker.NewApplicationFromDeps,
	))
}

// provideSMSSender 按配置、阿里云顶层凭证与运行环境构造 Worker 消费 sms 队列使用的统一短信下发通道。
func provideSMSSender(config *conf.Configs, logger *slog.Logger) sms.Sender {
	return sms.NewFromConfig(config.SMS, config.Aliyun, config.Server.Env, logger)
}

// provideEmailSender 按配置构造 Worker 消费 email 队列使用的统一邮件下发通道（默认日志桩实现）。
func provideEmailSender(config *conf.Configs, logger *slog.Logger) email.Sender {
	return email.NewFromConfig(config.Email, logger)
}

// provideProductDBManager 创建 Worker 使用的多产品连接池管理器、挂载 Redis 共享缓存并注册进程退出清理回调。
func provideProductDBManager(config *conf.Configs, lookup *bridge.ProductMetaAdapter, cache *redisx.Cache, metrics *observability.Metrics) (*productdata.ProductDBManager, func()) {
	manager := productdata.NewProductDBManager(config.Data.Product, lookup, metrics).SetCache(cache)
	return manager, func() { _ = manager.Close() }
}
