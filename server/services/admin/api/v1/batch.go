package v1

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"project.com/services/common/batch"
)

// NewBatchQueryHandler 创建管理端只读聚合查询处理器，限定 /admin/v1/ 路由、禁止递归与登录态接口并允许子项指定 X-Product-Key。
func NewBatchQueryHandler(target http.Handler) gin.HandlerFunc {
	executor := batch.NewExecutor(target, batch.Config{
		AllowedPrefix:      "/admin/v1/",
		ForbiddenPaths:     []string{"/admin/v1/batch/query", "/admin/v1/auth/login", "/admin/v1/auth/logout"},
		AllowSubProductKey: true,
		PrincipalGinKey:    "admin_principal",
		MaxRequests:        batch.DefaultMaxRequests,
		MaxConcurrency:     batch.DefaultMaxConcurrency,
		SubRequestTimeout:  batch.DefaultSubTimeout,
	})
	return executor.Handler()
}
