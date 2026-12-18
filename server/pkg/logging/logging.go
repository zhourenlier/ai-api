// Package logging 负责构造带统一服务标识的结构化 JSON 日志记录器。
package logging

import (
	"log/slog"
	"os"

	"project.com/conf"
)

// New 创建输出至标准输出的结构化 JSON slog.Logger，并固定附加 service 字段。
func New(config *conf.Configs) *slog.Logger {
	return slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo})).With("service", config.Server.Service)
}
