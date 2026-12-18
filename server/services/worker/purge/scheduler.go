// Package purge 提供公共定时清理服务，通过 PostgreSQL 咨询锁互斥并按注册顺序串行执行全部清理 Task。
package purge

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"project.com/conf"
	"project.com/pkg/observability"
)

const purgeLockName = "worker_housekeeping_purge"

// Store 定义公共清理服务所需的全局咨询锁与主库 Outbox 分批删除窄接口。
type Store interface {
	WithPurgeLock(ctx context.Context, lockName string, fn func(context.Context) error) (bool, error)
	PurgeSentBatch(ctx context.Context, before time.Time, batchSize int) (int64, error)
}

// Task 定义公共定时清理服务可调度的标准清理任务接口，所有任务在全局互斥锁内严格串行执行。
type Task interface {
	Name() string
	Clean(ctx context.Context) (deleted int64, err error)
}

// ExtraTask 是 Task 的兼容别名，便于平滑接入扩展清理任务。
type ExtraTask = Task

// Scheduler 作为公共定时清理服务，按日或按周互斥调度所有注册的清理任务串行执行。
type Scheduler struct {
	cfg      conf.Housekeeping
	location *time.Location
	store    Store
	tasks    []Task
	logger   *slog.Logger
	metrics  *observability.Metrics
}

// NewHousekeepingScheduler 使用独立 worker.housekeeping 配置创建公共定时清理调度器。
func NewHousekeepingScheduler(
	cfg conf.Housekeeping,
	location *time.Location,
	store Store,
	logger *slog.Logger,
	metrics *observability.Metrics,
) *Scheduler {
	if cfg.Weekday < 0 || cfg.Weekday > 6 {
		cfg.Weekday = 1
	}
	if cfg.Time == "" {
		cfg.Time = "03:00"
	}
	if cfg.BatchSize <= 0 {
		cfg.BatchSize = 1000
	}
	if cfg.Tasks.OutboxSent.RetentionDays <= 0 {
		cfg.Tasks.OutboxSent.RetentionDays = 7
	}
	if location == nil {
		location = time.FixedZone("Asia/Shanghai", 8*3600)
	}
	if logger == nil {
		logger = slog.Default()
	}
	if metrics == nil {
		metrics = observability.NewMetrics()
	}
	s := &Scheduler{
		cfg:      cfg,
		location: location,
		store:    store,
		logger:   logger,
		metrics:  metrics,
	}
	if cfg.Tasks.OutboxSent.IsEnabled() {
		s.AddTask(newOutboxPurgeTask(store, cfg.Tasks.OutboxSent.RetentionDays, cfg.BatchSize, 100*time.Millisecond, logger, metrics))
	}
	return s
}

// NewScheduler 向后兼容旧 conf.OutboxPurge 入参构造公共定时清理调度器。
func NewScheduler(cfg conf.OutboxPurge, store Store, logger *slog.Logger, metrics *observability.Metrics) *Scheduler {
	enabled := cfg.Enabled
	hk := conf.Housekeeping{
		Enabled:   &enabled,
		Weekday:   cfg.Weekday,
		Time:      cfg.Time,
		BatchSize: cfg.BatchSize,
		Tasks: conf.HousekeepingTasks{
			OutboxSent: conf.HousekeepingTaskToggle{
				RetentionDays: cfg.RetentionDays,
			},
		},
	}
	return NewHousekeepingScheduler(hk, nil, store, logger, metrics)
}

// AddTask 向公共清理服务注册按顺序串行执行的清理任务。
func (s *Scheduler) AddTask(task Task) *Scheduler {
	if task != nil {
		s.tasks = append(s.tasks, task)
	}
	return s
}

// Run 启动定时清理循环，在到达目标时间后互斥串行执行全部已注册清理任务并响应上下文取消。
func (s *Scheduler) Run(ctx context.Context) error {
	if !s.cfg.IsEnabled() {
		s.logger.Info("housekeeping purge disabled by configuration")
		return nil
	}
	for {
		now := time.Now().In(s.location)
		var (
			nextAt time.Time
			err    error
		)
		if s.cfg.Daily {
			nextAt, err = NextDailyRunTime(now, s.cfg.Time)
		} else {
			nextAt, err = NextRunTime(now, s.cfg.Weekday, s.cfg.Time)
		}
		if err != nil {
			return err
		}
		wait := time.Until(nextAt)
		if wait < time.Second {
			wait = time.Second
		}
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil
		case <-timer.C:
			if _, purgeErr := s.PurgeOnce(ctx); purgeErr != nil && ctx.Err() == nil {
				s.logger.Error("housekeeping.purge.failed", "error", purgeErr)
			}
		}
	}
}

// PurgeOnce 在获取 PostgreSQL 会话级咨询锁后串行执行全部注册任务，并统一汇总返回全部错误。
func (s *Scheduler) PurgeOnce(ctx context.Context) (int64, error) {
	return s.runTasks(ctx, s.tasks)
}

// PurgeTask 在咨询锁内按名称单次执行指定清理任务（为空时执行全部任务），供 CLI -run-once 调用。
func (s *Scheduler) PurgeTask(ctx context.Context, taskName string) (int64, error) {
	trimmed := strings.TrimSpace(taskName)
	if trimmed == "" || trimmed == "all" {
		return s.PurgeOnce(ctx)
	}
	var selected []Task
	for _, task := range s.tasks {
		if task.Name() == trimmed {
			selected = append(selected, task)
		}
	}
	if len(selected) == 0 {
		return 0, fmt.Errorf("unknown housekeeping task %q", trimmed)
	}
	return s.runTasks(ctx, selected)
}

// runTasks 在单个 PostgreSQL 咨询锁内按顺序串行执行给定任务切片并汇总所有任务错误。
func (s *Scheduler) runTasks(ctx context.Context, tasks []Task) (int64, error) {
	var totalDeleted int64
	started := time.Now()
	acquired, err := s.store.WithPurgeLock(ctx, purgeLockName, func(lockCtx context.Context) error {
		s.logger.Info("housekeeping.purge.started", "task_count", len(tasks))
		var errs []error
		for _, task := range tasks {
			if lockCtx.Err() != nil {
				return lockCtx.Err()
			}
			taskStarted := time.Now()
			deleted, taskErr := task.Clean(lockCtx)
			totalDeleted += deleted
			if taskErr != nil {
				errs = append(errs, fmt.Errorf("%s: %w", task.Name(), taskErr))
				s.logger.Error("housekeeping.purge.task_failed",
					"task", task.Name(),
					"deleted", deleted,
					"duration_ms", time.Since(taskStarted).Milliseconds(),
					"error", taskErr,
				)
				continue
			}
			s.logger.Info("housekeeping.purge.task_finished",
				"task", task.Name(),
				"deleted", deleted,
				"duration_ms", time.Since(taskStarted).Milliseconds(),
			)
		}
		s.logger.Info("housekeeping.purge.finished", "deleted", totalDeleted, "duration_ms", time.Since(started).Milliseconds())
		return errors.Join(errs...)
	})
	if err != nil {
		return totalDeleted, err
	}
	if !acquired {
		s.logger.Info("housekeeping.purge.skipped", "reason", "lock_busy")
	}
	return totalDeleted, nil
}

// NextRunTime 按给定当前时间、目标星期（0=周日, 1=周一...6=周六）与 HH:MM 计算下一次按周清理时刻。
func NextRunTime(now time.Time, weekday int, clock string) (time.Time, error) {
	if weekday < 0 || weekday > 6 {
		return time.Time{}, fmt.Errorf("invalid purge weekday %d", weekday)
	}
	hour, minute, err := parseClock(clock)
	if err != nil {
		return time.Time{}, err
	}
	daysAhead := (weekday - int(now.Weekday()) + 7) % 7
	candidate := time.Date(now.Year(), now.Month(), now.Day()+daysAhead, hour, minute, 0, 0, now.Location())
	if !candidate.After(now) {
		candidate = candidate.AddDate(0, 0, 7)
	}
	return candidate, nil
}

// NextDailyRunTime 按给定当前时间与 HH:MM 计算下一次每日清理时刻。
func NextDailyRunTime(now time.Time, clock string) (time.Time, error) {
	hour, minute, err := parseClock(clock)
	if err != nil {
		return time.Time{}, err
	}
	candidate := time.Date(now.Year(), now.Month(), now.Day(), hour, minute, 0, 0, now.Location())
	if !candidate.After(now) {
		candidate = candidate.AddDate(0, 0, 1)
	}
	return candidate, nil
}

// parseClock 解析 HH:MM 格式的 24 小时制时间字符串。
func parseClock(clock string) (int, int, error) {
	parts := strings.Split(strings.TrimSpace(clock), ":")
	if len(parts) != 2 {
		return 0, 0, fmt.Errorf("invalid purge time %q (expected HH:MM)", clock)
	}
	hour, err := strconv.Atoi(parts[0])
	if err != nil || hour < 0 || hour > 23 {
		return 0, 0, fmt.Errorf("invalid purge hour in %q", clock)
	}
	minute, err := strconv.Atoi(parts[1])
	if err != nil || minute < 0 || minute > 59 {
		return 0, 0, fmt.Errorf("invalid purge minute in %q", clock)
	}
	return hour, minute, nil
}
