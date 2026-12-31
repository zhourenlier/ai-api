// Command worker 提供公用队列消费处理器、主库 Outbox 补发器与每周清理调度器的统一进程入口，支持 -queue 指定单队列消费。
package main

import (
	"context"
	"flag"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"project.com/conf"
	"project.com/pkg/logging"
	"project.com/services/worker/internal/worker"
)

// main 解析命令行队列参数与配置并启动 Worker 进程；支持 -run-once=housekeeping[:task] 单次执行清理任务。
func main() {
	var queueName string
	var concurrency int
	var auxiliaryFlag string
	var runOnce string
	flag.StringVar(&queueName, "queue", "all", "目标消费队列（all、platform、product、sms、逗号组合或完整工作队列名）")
	flag.IntVar(&concurrency, "concurrency", 0, "覆盖目标队列的消费并发协程数（0 表示沿用配置）")
	flag.StringVar(&auxiliaryFlag, "auxiliary", "", "是否附带运行主库 Outbox 补发与清理（true/false，留空按队列自动决策）")
	flag.StringVar(&runOnce, "run-once", "", "单次执行内置运维任务后退出（如 housekeeping 或 housekeeping:outbox_sent）")

	loaded := conf.NewConfig()
	loaded.Server.Service = "worker"
	logger := logging.New(loaded)
	auxPtr := parseOptionalBool(auxiliaryFlag)
	if strings.TrimSpace(runOnce) != "" {
		enabled := true
		auxPtr = &enabled
	}
	opts := worker.Options{
		Queue:       strings.TrimSpace(queueName),
		Concurrency: concurrency,
		Auxiliary:   auxPtr,
	}
	application, cleanup, err := wireWorker(loaded, opts)
	if err != nil {
		logger.Error("build worker application", "error", err)
		os.Exit(1)
	}
	defer cleanup()
	runCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if target := strings.TrimSpace(runOnce); target != "" {
		if err := executeRunOnce(runCtx, application, target, logger); err != nil {
			logger.Error("worker run-once failed", "target", target, "error", err)
			os.Exit(1)
		}
		return
	}
	if err := application.Run(runCtx); err != nil {
		logger.Error("worker stopped", "error", err)
		os.Exit(1)
	}
}

// executeRunOnce 解析并单次执行 Worker 内置运维任务（支持 housekeeping、housekeeping:<task>、inspect:alerts 与 rollup:stats）。
func executeRunOnce(ctx context.Context, application *worker.Application, target string, logger interface{ Info(string, ...any) }) error {
	if target == "rollup:stats" {
		updated, err := application.RunStatRollupOnce(ctx)
		if err == nil {
			logger.Info("worker stat rollup run-once completed", "products_updated", updated)
		}
		return err
	}
	if target == "inspect:alerts" {
		sent, err := application.RunAlertInspectOnce(ctx)
		if err == nil {
			logger.Info("worker alert inspect run-once completed", "alerts_sent", sent)
		}
		return err
	}
	if target == "housekeeping" {
		deleted, err := application.RunHousekeepingOnce(ctx, "all")
		if err == nil {
			logger.Info("worker housekeeping run-once completed", "task", "all", "deleted", deleted)
		}
		return err
	}
	if strings.HasPrefix(target, "housekeeping:") {
		taskName := strings.TrimPrefix(target, "housekeeping:")
		deleted, err := application.RunHousekeepingOnce(ctx, taskName)
		if err == nil {
			logger.Info("worker housekeeping run-once completed", "task", taskName, "deleted", deleted)
		}
		return err
	}
	return flag.ErrHelp
}

// parseOptionalBool 将可选布尔命令行字符串解析为指针，空值返回 nil 以启用默认策略。
func parseOptionalBool(raw string) *bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "true", "1", "yes":
		val := true
		return &val
	case "false", "0", "no":
		val := false
		return &val
	default:
		return nil
	}
}
