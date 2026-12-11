package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"project.com/conf"
	"project.com/pkg/logging"
	"project.com/services/worker/internal/worker"
)

func main() {
	loaded := conf.NewConfig()
	logger := logging.New(loaded)
	application, err := worker.NewApplication(loaded, logger)
	if err != nil {
		logger.Error("build worker application", "error", err)
		return
	}
	defer application.Close()
	context, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := application.Run(context); err != nil {
		logger.Error("worker stopped", "error", err)
	}
}
