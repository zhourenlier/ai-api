// Package worker 负责装配 Worker 进程的全部基础设施资源、双队列消费者、Outbox 补发器与公共串行清理调度器。
package worker

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"project.com/conf"
	defaultdata "project.com/data/default"
	productdata "project.com/data/product"
	"project.com/pkg/alert"
	"project.com/pkg/email"
	"project.com/pkg/messaging"
	"project.com/pkg/observability"
	"project.com/pkg/paygateway"
	"project.com/pkg/paygateway/alipay"
	"project.com/pkg/paygateway/wechat"
	"project.com/pkg/redisx"
	"project.com/pkg/sms"
	"project.com/services/worker/consumer"
	"project.com/services/worker/consumer/handlers"
	"project.com/services/worker/purge"
	"project.com/services/worker/relay"
)

// Deps 聚合由 Wire 注入的 Worker 核心依赖，避免手动重复编排资源清理。
type Deps struct {
	Config            *conf.Configs
	Options           Options
	Logger            *slog.Logger
	Metrics           *observability.Metrics
	Products          *defaultdata.ProductProvider
	PaymentAccounts   *defaultdata.PaymentAccountProvider
	Outbox            *defaultdata.OutboxEventProvider
	Processed         *defaultdata.ProcessedMessageProvider
	OperationLogs     *defaultdata.AdminOperationLogProvider
	LoginLogs         *defaultdata.AdminLoginLogProvider
	MessageClient     *messaging.Client
	FailedStore       messaging.FailedMessageStore
	ProductDBs        *productdata.ProductDBManager
	Dashboard         *defaultdata.DashboardProvider
	DAUStore          *redisx.DAUStore
	RedisCache        *redisx.Cache
	RedisLocker       *redisx.Locker
	AlertDeduplicator *redisx.AlertDeduplicator
	SMSSender         sms.Sender
	EmailSender       email.Sender
}

// Application 承载公用队列消费者与可选 Outbox 补发/公共清理/订单自愈巡检/告警巡检/大盘汇总/指标服务的统一生命周期。
type Application struct {
	consumers     []*consumer.Consumer
	relay         *relay.Relay
	purger        *purge.Scheduler
	reconciler    *orderReconciler
	inspector     *alertInspector
	statRollup    *statRollupRunner
	metricsServer *observability.MetricsServer
	logger        *slog.Logger
}

// NewApplicationFromDeps 基于 Wire 注入的依赖构建 Worker 应用实例。
func NewApplicationFromDeps(deps Deps) (*Application, error) {
	if deps.Config == nil || !deps.Config.Worker.Enabled || deps.Config.Data.DefaultDatabase().Source == "" || deps.Config.RabbitMQ.Source == "" {
		return nil, fmt.Errorf("worker requires worker.enabled, data.database, and rabbitmq.source")
	}
	if err := deps.Config.Data.Product.Validate(true); err != nil {
		return nil, fmt.Errorf("worker product database config invalid: %w", err)
	}
	logger := deps.Logger
	if logger == nil {
		logger = slog.Default()
	}
	inspectMigratedProducts(deps.Products, deps.Config.Data.Product, logger, deps.Metrics)

	analyticsLoc := deps.Config.Analytics.Location()
	retryPublisher := messaging.NewPublisher(deps.MessageClient, deps.FailedStore, logger, deps.Metrics).SetPrefix(deps.Config.RabbitMQ.Prefix)
	registry, err := buildUnifiedRegistry(unifiedRegistryInput{
		Products:            deps.Products,
		Manager:             deps.ProductDBs,
		ProductCfg:          deps.Config.Data.Product,
		Cache:               deps.RedisCache,
		Locker:              deps.RedisLocker,
		Publisher:           retryPublisher,
		SMSSender:           deps.SMSSender,
		SMSCfg:              deps.Config.SMS,
		EmailSender:         deps.EmailSender,
		Metrics:             deps.Metrics,
		Location:            analyticsLoc,
		AllowPrivateWebhook: strings.EqualFold(deps.Config.Server.Env, "dev"),
		Logger:              logger,
	})
	if err != nil {
		return nil, err
	}
	queueSpecs, err := ResolveTargetQueues(deps.MessageClient.Topology(), deps.Options.Queue)
	if err != nil {
		return nil, err
	}
	consumers := buildQueueConsumers(queueConsumerBuildInput{
		Specs:               queueSpecs,
		ConcurrencyOverride: deps.Options.Concurrency,
		ProcessedRepo:       deps.Processed,
		MessageClient:       deps.MessageClient,
		RetryPublisher:      retryPublisher,
		Registry:            registry,
		Logger:              logger,
		Metrics:             deps.Metrics,
	})
	runAux := shouldRunAuxiliary(deps.Options)
	var outboxRelay *relay.Relay
	var purger *purge.Scheduler
	var reconciler *orderReconciler
	if runAux {
		outboxRelay = relay.NewRelay(deps.Config.Outbox, &outboxRelayStoreAdapter{outbox: deps.Outbox}, deps.MessageClient, logger, deps.Metrics)
		purger = buildHousekeepingScheduler(deps, analyticsLoc, logger)
		secret := deps.Config.OAuth.SecretKey
		if secret == "" {
			secret = deps.Config.JwtAuth.Key
		}
		reconciler = newOrderReconciler(orderReconcilerInput{
			Products:        deps.Products,
			PaymentAccounts: deps.PaymentAccounts,
			Manager:         deps.ProductDBs,
			Publisher:       retryPublisher,
			Gateways: paygateway.NewRegistry(
				paygateway.NewCouponFreeGateway(),
				alipay.NewGateway(),
				wechat.NewGatewayWithBaseURL(deps.Config.Payment.EffectiveWechatAPIBase(deps.Config.Server.Env)),
			),
			Cipher: paygateway.NewSecretCipher(secret),
			Logger: logger,
		})
	}
	logger.Info("worker dependencies ready",
		"queue_mode", normalizeQueueTarget(deps.Options.Queue),
		"consumer_count", len(consumers),
		"auxiliary_enabled", runAux,
	)
	notifier := alert.NewNotifier(deps.Config, deps.AlertDeduplicator, deps.Metrics, logger)
	var inspector *alertInspector
	if deps.Config.Observability.Alert.IsEnabled() {
		inspector = newAlertInspector(deps.Config.Observability.Alert.Inspect, deps.Outbox, deps.Metrics, notifier, logger)
	}
	var statRollup *statRollupRunner
	if runAux {
		statRollup = newStatRollupRunner(deps.Products, deps.ProductDBs, deps.Dashboard, deps.DAUStore, analyticsLoc, logger)
	}
	metricsServer := observability.NewMetricsServer(deps.Config.Observability.Metrics, "worker", deps.Metrics, logger)

	return &Application{
		consumers:     consumers,
		relay:         outboxRelay,
		purger:        purger,
		reconciler:    reconciler,
		inspector:     inspector,
		statRollup:    statRollup,
		metricsServer: metricsServer,
		logger:        logger,
	}, nil
}

// inspectMigratedProducts 在 Worker 启动期自检已建库产品的库位置（仅记录告警，不阻断启动）。
func inspectMigratedProducts(productProvider *defaultdata.ProductProvider, cfg conf.ProductData, logger *slog.Logger, metrics *observability.Metrics) {
	migrated, listErr := productProvider.ListMigrated(context.Background())
	if listErr != nil || len(migrated) == 0 {
		return
	}
	inspectList := make([]productdata.InspectProduct, 0, len(migrated))
	for _, item := range migrated {
		inspectList = append(inspectList, productdata.InspectProduct{ID: item.ID, ProductKey: item.ProductKey, DBName: item.DbName})
	}
	productdata.InspectDatabaseLocations(context.Background(), cfg, inspectList, logger, metrics)
}

// unifiedRegistryInput 封装公用事件注册表构建所需依赖，保持函数参数简洁。
type unifiedRegistryInput struct {
	Products            *defaultdata.ProductProvider
	Manager             *productdata.ProductDBManager
	ProductCfg          conf.ProductData
	Cache               *redisx.Cache
	Locker              *redisx.Locker
	Publisher           *messaging.Publisher
	SMSSender           sms.Sender
	SMSCfg              conf.SMS
	EmailSender         email.Sender
	Metrics             *observability.Metrics
	Location            *time.Location
	AllowPrivateWebhook bool
	Logger              *slog.Logger
}

// buildUnifiedRegistry 将平台、产品、独立短信域与独立邮件域全部事件处理器注册到单一公用注册表中。
func buildUnifiedRegistry(input unifiedRegistryInput) (*consumer.Registry, error) {
	provisioner := productdata.NewProvisioner(input.ProductCfg)
	platformHandler := handlers.NewProductProvisionHandler(
		&productStateStoreAdapter{products: input.Products, cache: input.Cache},
		&provisionerAdapter{inner: provisioner, locker: input.Locker},
		input.Logger,
	)
	userHandler := handlers.NewUserRegisteredHandler(
		&productUserEventStoreAdapter{products: input.Products, manager: input.Manager},
		input.Logger,
	)
	sourceEventHandler := handlers.NewSourceEventReportedHandler(
		&productSourceEventStoreAdapter{products: input.Products, manager: input.Manager, cache: input.Cache, logger: input.Logger},
		input.Location,
		input.Logger,
	)
	smsStore := &productSMSStoreAdapter{
		products: input.Products,
		manager:  input.Manager,
		cache:    input.Cache,
		logger:   input.Logger,
	}
	smsHandler := handlers.NewSmsSendHandler(input.SMSSender, input.Metrics, input.Logger).WithStore(smsStore, input.SMSCfg)
	emailHandler := handlers.NewEmailSendHandler(input.EmailSender, input.Metrics, input.Logger)
	orderStore := &productOrderEventStoreAdapter{
		products:            input.Products,
		manager:             input.Manager,
		cache:               input.Cache,
		location:            input.Location,
		allowPrivateWebhook: input.AllowPrivateWebhook,
		logger:              input.Logger,
	}
	orderPaidHandler := handlers.NewOrderPaidHandler(orderStore, input.Publisher, input.Logger)
	orderRefundedHandler := handlers.NewOrderRefundedHandler(orderStore, input.Publisher, input.Logger)
	orderCallbackHandler := handlers.NewOrderCallbackHandler(orderStore, input.Publisher, input.Logger)
	pointOpHandler := handlers.NewPointOperationHandler(
		&productPointOperationStoreAdapter{products: input.Products, manager: input.Manager, cache: input.Cache, metrics: input.Metrics, logger: input.Logger},
		input.Logger,
	)
	return consumer.NewRegistry(
		platformHandler,
		userHandler,
		sourceEventHandler,
		smsHandler,
		emailHandler,
		orderPaidHandler,
		orderRefundedHandler,
		orderCallbackHandler,
		pointOpHandler,
	)
}

// queueConsumerBuildInput 封装公用消费处理器批量构建所需依赖，避免超长参数列表。
type queueConsumerBuildInput struct {
	Specs               []messaging.QueueSpec
	ConcurrencyOverride int
	ProcessedRepo       consumer.ProcessedMessageRepository
	MessageClient       *messaging.Client
	RetryPublisher      consumer.RetryPublisher
	Registry            *consumer.Registry
	Logger              *slog.Logger
	Metrics             *observability.Metrics
}

// buildQueueConsumers 为解析出的目标队列规格创建公用消费处理器实例集合。
func buildQueueConsumers(input queueConsumerBuildInput) []*consumer.Consumer {
	var consumers []*consumer.Consumer
	for _, spec := range input.Specs {
		count := spec.Consumers
		if input.ConcurrencyOverride > 0 {
			count = input.ConcurrencyOverride
		}
		if count <= 0 {
			count = 1
		}
		for i := 0; i < count; i++ {
			consumers = append(consumers, consumer.NewQueueConsumer(
				spec,
				input.ProcessedRepo,
				input.MessageClient,
				input.RetryPublisher,
				input.Registry,
				input.Logger,
				input.Metrics,
			))
		}
	}
	return consumers
}

// buildHousekeepingScheduler 按 worker.housekeeping 配置装配公共串行清理服务及独立启停的分区维护与清理任务。
func buildHousekeepingScheduler(deps Deps, location *time.Location, logger *slog.Logger) *purge.Scheduler {
	hk := deps.Config.Worker.Housekeeping
	scheduler := purge.NewHousekeepingScheduler(hk, location, deps.Outbox, logger, deps.Metrics)
	if hk.Tasks.LogPartitions.IsEnabled() {
		scheduler.AddTask(newProductLogPartitionsTask(
			deps.Products,
			deps.ProductDBs,
			location,
			hk.Tasks.LogPartitions.AheadMonths,
			logger,
		))
	}
	if hk.Tasks.SourceAnalytics.IsEnabled() {
		scheduler.AddTask(newProductAnalyticsPurgeTask(
			deps.Products,
			deps.ProductDBs,
			location,
			hk.Tasks.SourceAnalytics.RetentionDays,
			hk.BatchSize,
			logger,
		))
	}
	if hk.Tasks.AdminAuditLogs.IsEnabled() {
		scheduler.AddTask(newAdminAuditLogPurgeTask(
			deps.OperationLogs,
			deps.LoginLogs,
			location,
			hk.Tasks.AdminAuditLogs.OperationDays,
			hk.Tasks.AdminAuditLogs.LoginDays,
			logger,
		))
	}
	if hk.Tasks.UserSessions.IsEnabled() {
		scheduler.AddTask(newUserSessionsPurgeTask(
			deps.Products,
			deps.ProductDBs,
			location,
			hk.Tasks.UserSessions.RetentionDays,
			hk.BatchSize,
			logger,
		))
	}
	if hk.Tasks.TempOrders.IsEnabled() {
		scheduler.AddTask(newTempOrdersPurgeTask(
			deps.Products,
			deps.ProductDBs,
			hk.BatchSize,
			logger,
		))
	}
	if hk.Tasks.PointExpiration.IsEnabled() {
		scheduler.AddTask(newPointExpirationPurgeTask(
			deps.Products,
			deps.ProductDBs,
			deps.RedisCache,
			hk.BatchSize,
			logger,
		))
	}
	if hk.Tasks.PointHistory.IsEnabled() {
		scheduler.AddTask(newPointHistoryPurgeTask(pointHistoryPurgeInput{
			Products:           deps.Products,
			Manager:            deps.ProductDBs,
			Cache:              deps.RedisCache,
			Metrics:            deps.Metrics,
			RetentionDays:      hk.Tasks.PointHistory.RetentionDays,
			FreezeTimeoutHours: hk.Tasks.PointHistory.FreezeTimeoutHours,
			BatchSize:          hk.BatchSize,
			Logger:             logger,
		}))
	}
	if hk.Tasks.ProcessedMessages.IsEnabled() {
		scheduler.AddTask(newProcessedMessagesPurgeTask(processedMessagesPurgeInput{
			MasterProcessed: deps.Processed,
			Products:        deps.Products,
			Manager:         deps.ProductDBs,
			Location:        location,
			RetentionDays:   hk.Tasks.ProcessedMessages.RetentionDays,
			BatchSize:       hk.BatchSize,
			Logger:          logger,
		}))
	}
	if hk.Tasks.SMSSendLogs.IsEnabled() {
		scheduler.AddTask(newSMSSendLogsPurgeTask(
			deps.Products,
			deps.ProductDBs,
			location,
			hk.Tasks.SMSSendLogs.RetentionDays,
			hk.BatchSize,
			deps.Metrics,
		).withLogger(logger))
	}
	return scheduler
}

// Run 并发启动目标队列消费者及可选的 Outbox 补发、公共清理、巡检告警与独立内网指标服务，等待全部协程优雅退出。
func (application *Application) Run(ctx context.Context) error {
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	application.metricsServer.Start(runCtx)

	errCh := make(chan error, len(application.consumers)+5)
	var wg sync.WaitGroup

	for _, c := range application.consumers {
		item := c
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := item.Run(runCtx); err != nil && runCtx.Err() == nil {
				errCh <- err
				cancel()
			}
		}()
	}
	if application.relay != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := application.relay.Run(runCtx); err != nil && runCtx.Err() == nil {
				errCh <- err
				cancel()
			}
		}()
	}
	if application.purger != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := application.purger.Run(runCtx); err != nil && runCtx.Err() == nil {
				errCh <- err
				cancel()
			}
		}()
	}
	if application.reconciler != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := application.reconciler.Run(runCtx); err != nil && runCtx.Err() == nil {
				errCh <- err
				cancel()
			}
		}()
	}
	if application.inspector != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := application.inspector.Run(runCtx); err != nil && runCtx.Err() == nil {
				errCh <- err
				cancel()
			}
		}()
	}
	if application.statRollup != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := application.statRollup.Run(runCtx); err != nil && runCtx.Err() == nil {
				errCh <- err
				cancel()
			}
		}()
	}

	wg.Wait()
	close(errCh)
	for err := range errCh {
		if err != nil {
			return err
		}
	}
	return nil
}

// RunHousekeepingOnce 立即执行一次公共串行清理任务（taskName 为空或 all 表示全部任务），供 -run-once 调用。
func (application *Application) RunHousekeepingOnce(ctx context.Context, taskName string) (int64, error) {
	if application.purger == nil {
		return 0, fmt.Errorf("housekeeping scheduler is not initialized")
	}
	return application.purger.PurgeTask(ctx, taskName)
}

// RunAlertInspectOnce 立即执行一次告警巡检（刷新 Outbox Gauge 并按阈值推送告警），供 -run-once=inspect:alerts 调用。
func (application *Application) RunAlertInspectOnce(ctx context.Context) (int, error) {
	if application.inspector == nil {
		return 0, fmt.Errorf("alert inspector is not enabled")
	}
	return application.inspector.InspectOnce(ctx), nil
}

// RunStatRollupOnce 立即执行一次经营大盘全产品今日+昨日数据滚动聚合，供 -run-once=rollup:stats 调用。
func (application *Application) RunStatRollupOnce(ctx context.Context) (int, error) {
	if application.statRollup == nil {
		return 0, fmt.Errorf("stat rollup runner is not initialized")
	}
	return application.statRollup.RunOnce(ctx)
}
