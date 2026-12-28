// Package batch 提供面向 HTTP 服务的进程内只读聚合查询执行引擎与统一数据结构。
package batch

import (
	"encoding/json"
	"time"
)

const (
	// DefaultMaxRequests 定义单次聚合查询允许携带的最大子请求数量。
	DefaultMaxRequests = 10
	// DefaultMaxConcurrency 定义单次聚合查询内部允许的最大并发协程数。
	DefaultMaxConcurrency = 5
	// DefaultSubTimeout 定义单个子请求的默认执行超时时间。
	DefaultSubTimeout = 3 * time.Second
)

// Config 描述单个服务挂载聚合查询引擎时的安全边界与并发参数。
type Config struct {
	AllowedPrefix      string
	ForbiddenPaths     []string
	AllowSubProductKey bool
	PrincipalGinKey    string
	ProductGinKey      string
	MaxRequests        int
	MaxConcurrency     int
	SubRequestTimeout  time.Duration
}

// SubRequest 描述聚合查询请求中的单条只读子查询项。
type SubRequest struct {
	Key     string            `json:"key" binding:"required"`
	Path    string            `json:"path" binding:"required"`
	Query   map[string]string `json:"query,omitempty"`
	Headers map[string]string `json:"headers,omitempty"`
}

// QueryRequest 描述聚合查询接口的标准 JSON 请求体。
type QueryRequest struct {
	Requests []SubRequest `json:"requests" binding:"required"`
}

// SubResult 描述单条子查询经内存路由执行后返回的标准化结果。
type SubResult struct {
	Status  int             `json:"status"`
	Code    string          `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

// QueryResponse 描述聚合查询接口 data 字段中的按 key 映射结果集合。
type QueryResponse struct {
	Results map[string]SubResult `json:"results"`
}
