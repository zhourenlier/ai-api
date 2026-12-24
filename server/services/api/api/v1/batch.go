package v1

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"project.com/services/common"
	"project.com/services/common/batch"
)

// NewBatchQueryHandler 创建用户端只读聚合查询处理器，限定仅可调用 /api/v1/ 下只读路由且禁止篡改产品标识。
func NewBatchQueryHandler(target http.Handler) gin.HandlerFunc {
	executor := batch.NewExecutor(target, batch.Config{
		AllowedPrefix:      "/api/v1/",
		ForbiddenPaths:     []string{"/api/v1/batch/query"},
		AllowSubProductKey: false,
		PrincipalGinKey:    common.UserPrincipalContextKey,
		MaxRequests:        batch.DefaultMaxRequests,
		MaxConcurrency:     batch.DefaultMaxConcurrency,
		SubRequestTimeout:  batch.DefaultSubTimeout,
	})
	return executor.Handler()
}
