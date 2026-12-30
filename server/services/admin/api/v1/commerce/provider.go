// Package commerce 承载管理端优惠券、会员授权与订单退款回调等商业化 HTTP 处理器。
package commerce

import (
	"github.com/gin-gonic/gin"
	"github.com/google/wire"
	"project.com/pkg/httpmw"
	"project.com/pkg/httpx"
	"project.com/services/admin/api/v1/httpkit"
	"project.com/services/admin/model"
)

const auditTargetIDKey = httpkit.AuditTargetIDKey

// ProviderSet 聚合管理端商业化模块全部 HTTP Handler 构造器供 Wire 注入使用。
var ProviderSet = wire.NewSet(
	NewCouponServer,
	NewMembershipServer,
	NewOrderServer,
	NewPaymentAccountServer,
	NewPointServer,
)

type pageResponse[T any] = httpx.PageResponse[T]

// requireProduct 提取经 ResolveProduct 写入上下文的整数产品标识，缺失时返回 400。
func requireProduct(ctx *gin.Context) (httpmw.ProductContext, bool) {
	return httpmw.RequireProductContext(ctx)
}

// currentPrincipal 读取认证中间件写入上下文的当前管理员主体信息。
func currentPrincipal(ctx *gin.Context) model.Principal {
	return httpkit.CurrentPrincipal(ctx)
}

// parsePathID 解析路由路径参数 :id 为整数。
func parsePathID(ctx *gin.Context) int {
	return httpx.ParsePathID(ctx)
}

// parsePage 提取标准分页查询参数 page 与 pageSize。
func parsePage(ctx *gin.Context) model.Page {
	return httpkit.ParsePage(ctx)
}

// parseOptInt 解析可选的非负整数查询参数，空字符串返回 nil。
func parseOptInt(raw string) (*int, error) {
	return httpx.ParseOptNonNegativeInt(raw)
}

// parseOptBool 解析可选的布尔查询参数，空字符串返回 nil。
func parseOptBool(raw string) (*bool, error) {
	return httpx.ParseOptBool(raw)
}

// writeError 将管理端领域错误映射为统一 HTTP 状态码与错误信封。
func writeError(ctx *gin.Context, err error) {
	httpkit.WriteError(ctx, err)
}
