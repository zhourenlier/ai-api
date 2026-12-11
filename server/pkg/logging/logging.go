package logging

import (
	"log/slog"
	"os"

	"project.com/conf"
)

func New(config *conf.Configs) *slog.Logger {
	return slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo})).With("service", config.Server.Service)
}
