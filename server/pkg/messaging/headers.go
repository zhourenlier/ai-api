package messaging

import "github.com/rabbitmq/amqp091-go"

func cloneHeaders(source amqp091.Table) amqp091.Table {
	result := make(amqp091.Table, len(source)+3)
	for key, value := range source {
		result[key] = value
	}
	return result
}

func retryCount(headers amqp091.Table) int {
	switch value := headers["x-retry-count"].(type) {
	case int32:
		return int(value)
	case int64:
		return int(value)
	case int:
		return value
	default:
		return 0
	}
}
