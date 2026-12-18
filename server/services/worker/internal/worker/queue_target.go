package worker

import (
	"fmt"

	"project.com/pkg/messaging"
)

// Options 描述 Worker 进程的命令行消费目标、并发覆盖与辅助任务开关。
type Options struct {
	Queue       string
	Concurrency int
	Auxiliary   *bool
}

// ResolveTargetQueues 根据命令行 -queue 参数解析需要消费的队列规格列表（支持 all、platform、product 或完整队列名）。
func ResolveTargetQueues(topology messaging.TopologyConfig, target string) ([]messaging.QueueSpec, error) {
	normalized := normalizeQueueTarget(target)
	if normalized == "all" {
		return topology.AllQueues(), nil
	}
	spec, ok := topology.QueueByName(normalized)
	if !ok {
		return nil, fmt.Errorf("unknown worker queue %q (supported: all, platform, product, or full work queue name)", target)
	}
	return []messaging.QueueSpec{spec}, nil
}

// normalizeQueueTarget 规范化命令行队列选择参数，空值默认回退 all。
func normalizeQueueTarget(target string) string {
	if target == "" {
		return "all"
	}
	return target
}

// shouldRunAuxiliary 判断当前进程是否附带运行主库 Outbox Relay 与公共清理调度器。
func shouldRunAuxiliary(opts Options) bool {
	if opts.Auxiliary != nil {
		return *opts.Auxiliary
	}
	mode := normalizeQueueTarget(opts.Queue)
	return mode == "all" || mode == messaging.DomainPlatform
}
