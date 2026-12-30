package httpx

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

// PageResponse 描述通用的分页列表响应结构。
type PageResponse[T any] struct {
	Items    []T `json:"items"`
	Total    int `json:"total"`
	Page     int `json:"page"`
	PageSize int `json:"pageSize"`
}

// RequestID 读取中间件写入 Gin 上下文的请求追踪标识。
func RequestID(ctx *gin.Context) string {
	value, _ := ctx.Get(RequestIDKey)
	id, _ := value.(string)
	return id
}

// ParsePathID 解析路由路径参数 :id 为整数，非法时返回 0。
func ParsePathID(ctx *gin.Context) int {
	value, _ := strconv.Atoi(ctx.Param("id"))
	return value
}

// RequirePositivePathID 解析路由路径参数 :id 为正整数；非法时按调用方给定的业务码与文案写入 400 响应并返回 false，供各 Handler 保留既有错误语义。
func RequirePositivePathID(ctx *gin.Context, code, message string) (int, bool) {
	value, err := strconv.Atoi(strings.TrimSpace(ctx.Param("id")))
	if err != nil || value <= 0 {
		Failure(ctx, http.StatusBadRequest, code, message)
		return 0, false
	}
	return value, true
}

// ParsePage 解析并归一化标准分页查询参数（默认 page=1, pageSize=20，超过 100 自动截断为 100）。
func ParsePage(ctx *gin.Context) (int, int) {
	page := 1
	if value, err := strconv.Atoi(ctx.DefaultQuery("page", "1")); err == nil && value > 0 {
		page = value
	}
	pageSize := 20
	if value, err := strconv.Atoi(ctx.DefaultQuery("pageSize", "20")); err == nil && value > 0 {
		if value > 100 {
			pageSize = 100
		} else {
			pageSize = value
		}
	}
	return page, pageSize
}

// ParseOptNonNegativeInt 解析可选的非负整数查询参数，空字符串返回 nil。
func ParseOptNonNegativeInt(raw string) (*int, error) {
	cleaned := strings.TrimSpace(raw)
	if cleaned == "" {
		return nil, nil
	}
	value, err := strconv.Atoi(cleaned)
	if err != nil || value < 0 {
		return nil, errors.New("invalid integer")
	}
	return &value, nil
}

// ParseOptBool 解析可选的布尔查询参数，空字符串返回 nil。
func ParseOptBool(raw string) (*bool, error) {
	cleaned := strings.TrimSpace(raw)
	if cleaned == "" {
		return nil, nil
	}
	value, err := strconv.ParseBool(cleaned)
	if err != nil {
		return nil, err
	}
	return &value, nil
}
