package model

const (
	// OutboxStatusPending 表示 Outbox 记录等待补发。
	OutboxStatusPending = 1
	// OutboxStatusSent 表示 Outbox 记录已成功补发至 RabbitMQ。
	OutboxStatusSent = 2
	// OutboxStatusDead 表示 Outbox 记录达到最大补发上限，转入死信永久保留。
	OutboxStatusDead = 3

	// OutboxSourcePublish 标识业务提交后直连发布失败转入的 Outbox 记录。
	OutboxSourcePublish = "publish"
	// OutboxSourceRetry 标识消费者投入重试队列失败转入的 Outbox 记录。
	OutboxSourceRetry = "retry"
)

var outboxStatusNames = map[int]string{
	OutboxStatusPending: "pending",
	OutboxStatusSent:    "sent",
	OutboxStatusDead:    "dead",
}

var outboxStatusLabels = map[int]string{
	OutboxStatusPending: "待补发",
	OutboxStatusSent:    "已发送",
	OutboxStatusDead:    "死信",
}

// IsValidOutboxStatus 校验 Outbox 状态是否处于合法范围（1~3）。
func IsValidOutboxStatus(status int) bool {
	_, ok := outboxStatusNames[status]
	return ok
}

// OutboxStatusName 返回 Outbox 状态对应的英文语义名，未知值返回 unknown。
func OutboxStatusName(status int) string {
	if name, ok := outboxStatusNames[status]; ok {
		return name
	}
	return "unknown"
}

// OutboxStatusLabel 返回 Outbox 状态对应的中文说明，未知值返回未知状态。
func OutboxStatusLabel(status int) string {
	if label, ok := outboxStatusLabels[status]; ok {
		return label
	}
	return "未知状态"
}
