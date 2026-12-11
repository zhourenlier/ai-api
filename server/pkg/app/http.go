package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"project.com/conf"
)

const shutdownTimeout = 10 * time.Second

type HTTPApplication struct {
	server *http.Server
	logger *slog.Logger
}

func NewHTTPApplication(config *conf.Configs, engine *gin.Engine, logger *slog.Logger) (*HTTPApplication, func(), error) {
	if config.Server.Http.Port == 0 {
		return nil, nil, fmt.Errorf("http server port must be positive")
	}
	application := &HTTPApplication{
		server: &http.Server{Addr: config.Server.Address(), Handler: engine, ReadHeaderTimeout: 5 * time.Second},
		logger: logger,
	}
	return application, func() {}, nil
}

func (application *HTTPApplication) Run(ctx context.Context) error {
	errorsChannel := make(chan error, 1)
	go func() {
		application.logger.Info("http server starting", "address", application.server.Addr)
		if err := application.server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errorsChannel <- err
		}
		close(errorsChannel)
	}()

	select {
	case err := <-errorsChannel:
		return err
	case <-ctx.Done():
		shutdownContext, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		application.logger.Info("http server stopping")
		return application.server.Shutdown(shutdownContext)
	}
}
