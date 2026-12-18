package messaging

import (
	"encoding/json"

	"github.com/rabbitmq/amqp091-go"
)

// cloneHeaders 深拷贝 AMQP Header 映射，避免修改原始投递对象。
func cloneHeaders(source amqp091.Table) amqp091.Table {
	result := make(amqp091.Table, len(source)+3)
	for key, value := range source {
		result[key] = value
	}
	return result
}

// retryCount 读取 AMQP Header 中的累计重试次数，兼容常见整数类型。
func retryCount(headers amqp091.Table) int {
	switch value := headers["x-retry-count"].(type) {
	case int32:
		return int(value)
	case int64:
		return int(value)
	case int:
		return value
	case float64:
		return int(value)
	default:
		return 0
	}
}

// encodeHeadersJSON 将 AMQP Header 序列化为 JSON 字符串，供写入主库 Outbox 使用。
func encodeHeadersJSON(headers amqp091.Table) string {
	if len(headers) == 0 {
		return "{}"
	}
	raw, err := json.Marshal(headers)
	if err != nil {
		return "{}"
	}
	return string(raw)
}

// decodeHeadersJSON 将 Outbox 存储的 JSON Header 还原为 AMQP Table，供补发程序原样投递。
func decodeHeadersJSON(raw string) amqp091.Table {
	if raw == "" || raw == "{}" {
		return nil
	}
	decoded := make(map[string]any)
	if err := json.Unmarshal([]byte(raw), &decoded); err != nil {
		return nil
	}
	table := make(amqp091.Table, len(decoded))
	for k, v := range decoded {
		if num, ok := v.(float64); ok {
			switch k {
			case "x-retry-count":
				table[k] = int32(num)
				continue
			case "x-delay", "x-product-id":
				table[k] = int64(num)
				continue
			}
		}
		table[k] = v
	}
	return table
}
