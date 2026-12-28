// Package commerce 承载管理端优惠券、会员授权与订单退款回调等商业化 HTTP 处理器。
package commerce

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/wire"
	"project.com/pkg/httpmw"
	"project.com/pkg/httpx"
	"project.com/services/admin/model"
)

const auditTargetIDKey = "audit.target_id"

// ProviderSet 聚合管理端商业化模块全部 HTTP Handler 构造器供 Wire 注入使用。
var ProviderSet = wire.NewSet(
	NewCouponServer,
	NewMembershipServer,
	NewOrderServer,
	NewPaymentAccountServer,
)

type pageResponse[T any] struct {
	Items    []T `json:"items"`
	Total    int `json:"total"`
	Page     int `json:"page"`
	PageSize int `json:"pageSize"`
}

// requireProduct 提取经 ResolveProduct 写入上下文的整数产品标识，缺失时返回 400。
func requireProduct(ctx *gin.Context) (httpmw.ProductContext, bool) {
	prod, ok := httpmw.GetProductContext(ctx)
	if !ok {
		httpx.Failure(ctx, http.StatusBadRequest, "PRODUCT_KEY_REQUIRED", "请求头缺少产品标识 X-Product-Key")
		return httpmw.ProductContext{}, false
	}
	return prod, true
}

// currentPrincipal 读取认证中间件写入上下文的当前管理员主体信息。
func currentPrincipal(ctx *gin.Context) model.Principal {
	value, _ := ctx.Get(model.PrincipalContextKey)
	p, _ := value.(model.Principal)
	return p
}

// parsePathID 解析路由路径参数 :id 为整数。
func parsePathID(ctx *gin.Context) int {
	v, _ := strconv.Atoi(ctx.Param("id"))
	return v
}

// parsePage 提取标准分页查询参数 page 与 pageSize。
func parsePage(ctx *gin.Context) model.Page {
	p, _ := strconv.Atoi(ctx.Query("page"))
	ps, _ := strconv.Atoi(ctx.Query("pageSize"))
	return model.Page{Page: p, PageSize: ps}.Normalize()
}

// parseOptInt 解析可选的非负整数查询参数，空字符串返回 nil。
func parseOptInt(raw string) (*int, error) {
	cleaned := strings.TrimSpace(raw)
	if cleaned == "" {
		return nil, nil
	}
	v, err := strconv.Atoi(cleaned)
	if err != nil || v < 0 {
		return nil, errors.New("invalid integer")
	}
	return &v, nil
}

// parseOptBool 解析可选的布尔查询参数，空字符串返回 nil。
func parseOptBool(raw string) (*bool, error) {
	cleaned := strings.TrimSpace(raw)
	if cleaned == "" {
		return nil, nil
	}
	v, err := strconv.ParseBool(cleaned)
	if err != nil {
		return nil, err
	}
	return &v, nil
}

// writeError 将管理端领域错误映射为统一 HTTP 状态码与错误信封。
func writeError(ctx *gin.Context, err error) {
	var domainErr *model.Error
	if errors.As(err, &domainErr) {
		status := http.StatusInternalServerError
		switch domainErr.Kind {
		case model.ErrorInvalid:
			status = http.StatusBadRequest
		case model.ErrorUnauthenticated:
			status = http.StatusUnauthorized
		case model.ErrorForbidden:
			status = http.StatusForbidden
		case model.ErrorNotFound:
			status = http.StatusNotFound
		case model.ErrorConflict:
			status = http.StatusConflict
		case model.ErrorUnavailable:
			status = http.StatusServiceUnavailable
		}
		httpx.Failure(ctx, status, domainErr.Code, domainErr.Message)
		return
	}
	httpx.Failure(ctx, http.StatusInternalServerError, "INTERNAL_ERROR", "服务暂时不可用")
}
