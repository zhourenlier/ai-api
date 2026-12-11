package worker

import (
	"context"
	"fmt"
	"log/slog"

	"project.com/conf"
	defaultdata "project.com/data/default"
	"project.com/pkg/messaging"
	"project.com/pkg/observability"
	"project.com/services/worker/consumer"
)

type Application struct {
	consumer *consumer.Consumer
	cleanup  []func()
}

func NewApplication(config *conf.Configs, logger *slog.Logger) (*Application, error) {
	if !config.Worker.Enabled || config.Data.DefaultDatabase().Source == "" || config.RabbitMQ.Source == "" {
		return nil, fmt.Errorf("worker requires worker.enabled, data.database, and rabbitmq.source")
	}
	dataLayer, closeDatabase, err := defaultdata.NewData(config)
	if err != nil {
		return nil, err
	}
	metrics := observability.NewMetrics()
	messageClient, closeMessaging, err := messaging.New(config, logger, metrics)
	if err != nil {
		closeDatabase()
		return nil, err
	}
	repository := defaultdata.NewProcessedMessageProvider(dataLayer)
	registry, err := consumer.NewRegistry()
	if err != nil {
		closeMessaging()
		closeDatabase()
		return nil, err
	}
	logger.Info("worker dependencies ready")
	return &Application{
		consumer: consumer.NewConsumer(repository, messageClient, registry, logger, metrics, config.Worker.MaxAttempts),
		cleanup:  []func(){closeMessaging, closeDatabase},
	}, nil
}

func (application *Application) Run(ctx context.Context) error {
	return application.consumer.Run(ctx)
}

func (application *Application) Close() {
	for _, cleanup := range application.cleanup {
		cleanup()
	}
}
