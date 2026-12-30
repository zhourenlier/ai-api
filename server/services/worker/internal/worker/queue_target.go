package worker

import (
	"fmt"
	"strings"

	"project.com/pkg/messaging"
)

// Options 描述 Worker 进程的命令行消费目标、并发覆盖与辅助任务开关。
type Options struct {
	Queue       string
	Concurrency int
	Auxiliary   *bool
}

// ResolveTargetQueues 根据命令行 -queue 参数解析需要消费的队列规格列表（支持 all、platform、product、sms、email、逗号组合或完整队列名）。
func ResolveTargetQueues(topology messaging.TopologyConfig, target string) ([]messaging.QueueSpec, error) {
	normalized := normalizeQueueTarget(target)
	if normalized == "all" {
		return topology.AllQueues(), nil
	}
	parts := strings.Split(normalized, ",")
	seen := make(map[string]bool, len(parts))
	specs := make([]messaging.QueueSpec, 0, len(parts))
	for _, raw := range parts {
		item := strings.TrimSpace(raw)
		if item == "" {
			continue
		}
		if item == "all" {
			return topology.AllQueues(), nil
		}
		spec, ok := topology.QueueByName(item)
		if !ok {
			return nil, fmt.Errorf("unknown worker queue %q (supported: all, platform, product, sms, email, points, comma-separated list, or full work queue name)", target)
		}
		if !seen[spec.WorkQueue] {
			seen[spec.WorkQueue] = true
			specs = append(specs, spec)
		}
	}
	if len(specs) == 0 {
		return nil, fmt.Errorf("unknown worker queue %q (supported: all, platform, product, sms, email, points, comma-separated list, or full work queue name)", target)
	}
	return specs, nil
}

// normalizeQueueTarget 规范化命令行队列选择参数，空值默认回退 all。
func normalizeQueueTarget(target string) string {
	trimmed := strings.TrimSpace(target)
	if trimmed == "" {
		return "all"
	}
	return trimmed
}

// shouldRunAuxiliary 判断当前进程是否附带运行主库 Outbox Relay 与公共清理调度器；独立运行 product/sms 队列时默认关闭。
func shouldRunAuxiliary(opts Options) bool {
	if opts.Auxiliary != nil {
		return *opts.Auxiliary
	}
	mode := normalizeQueueTarget(opts.Queue)
	if mode == "all" {
		return true
	}
	for _, raw := range strings.Split(mode, ",") {
		item := strings.TrimSpace(raw)
		if item == "all" || item == messaging.DomainPlatform {
			return true
		}
	}
	return false
}
