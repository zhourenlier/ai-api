//go:build wireinject

package main

import (
	"github.com/google/wire"
	"project.com/conf"
	"project.com/data/bridge"
	defaultdata "project.com/data/default"
	productdata "project.com/data/product"
	"project.com/pkg/logging"
	"project.com/pkg/messaging"
	"project.com/pkg/observability"
	"project.com/pkg/redisx"
	"project.com/services/worker/internal/worker"
)

// wireWorker 使用 Google Wire 装配 Worker 进程的全部基础设施、消费者、补发器、清理调度器与退出清理链。
func wireWorker(config *conf.Configs, opts worker.Options) (*worker.Application, func(), error) {
	panic(wire.Build(
		logging.New,
		observability.NewMetrics,
		defaultdata.ProviderSet,
		redisx.ProviderSet,
		bridge.NewOutboxStoreAdapter,
		bridge.NewProductMetaAdapter,
		messaging.New,
		provideProductDBManager,
		wire.Struct(new(worker.Deps), "*"),
		worker.NewApplicationFromDeps,
	))
}

// provideProductDBManager 创建 Worker 使用的多产品连接池管理器、挂载 Redis 共享缓存并注册进程退出清理回调。
func provideProductDBManager(config *conf.Configs, lookup *bridge.ProductMetaAdapter, cache *redisx.Cache, metrics *observability.Metrics) (*productdata.ProductDBManager, func()) {
	manager := productdata.NewProductDBManager(config.Data.Product, lookup, metrics).SetCache(cache)
	return manager, func() { _ = manager.Close() }
}
