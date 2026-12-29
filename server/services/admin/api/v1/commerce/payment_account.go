package commerce

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	sharedmodel "project.com/model"
	"project.com/pkg/httpmw"
	"project.com/pkg/httpx"
	"project.com/services/admin/model"
)

// PaymentAccountService 定义管理端全局支付账号池与产品支付渠道配置用例窄接口。
type PaymentAccountService interface {
	ListAccounts(ctx context.Context, filter model.AdminPaymentAccountListFilter, page model.Page) ([]model.AdminPaymentAccount, int, error)
	ListEnabledOptions(ctx context.Context, provider int) ([]model.AdminPaymentAccountOption, error)
	CreateAccount(ctx context.Context, input model.AdminPaymentAccountSaveInput) (model.AdminPaymentAccount, error)
	UpdateAccount(ctx context.Context, id int, input model.AdminPaymentAccountSaveInput) (model.AdminPaymentAccount, error)
	DeleteAccount(ctx context.Context, id int) error
	GetProductPaymentChannels(ctx context.Context, productID int, productKey string) (model.AdminProductPaymentChannelsView, error)
	UpdateProductPaymentChannels(ctx context.Context, productID int, productKey string, setting sharedmodel.PaymentChannelsSetting, updatedBy *int) (model.AdminProductPaymentChannelsView, error)
}

type paymentAccountSaveRequest struct {
	Provider            int                                    `json:"provider"`
	Code                string                                 `json:"code"`
	Name                string                                 `json:"name"`
	MchID               string                                 `json:"mchId"`
	AppID               string                                 `json:"appId"`
	SignMode            int                                    `json:"signMode"`
	IsSandbox           bool                                   `json:"isSandbox"`
	Status              int                                    `json:"status"`
	Remark              string                                 `json:"remark"`
	PrivateKey          string                                 `json:"privateKey"`
	AlipayPublicKey     string                                 `json:"alipayPublicKey"`
	AppCert             string                                 `json:"appCert"`
	AlipayPublicCert    string                                 `json:"alipayPublicCert"`
	AlipayRootCert      string                                 `json:"alipayRootCert"`
	WechatAPIV3Key      string                                 `json:"wechatApiV3Key"`
	WechatSerialNo      string                                 `json:"wechatSerialNo"`
	WechatPublicKeyID   string                                 `json:"wechatPublicKeyId"`
	WechatPublicKey     string                                 `json:"wechatPublicKey"`
	WechatPlatformCert  string                                 `json:"wechatPlatformCert"`
	WechatMPSecret      string                                 `json:"wechatMpSecret"`
	WechatMiniAppSecret string                                 `json:"wechatMiniAppSecret"`
	WechatAppIDs        sharedmodel.PaymentAccountWechatAppIDs `json:"wechatAppIds"`
	NotifyURLOverride   string                                 `json:"notifyUrlOverride"`
}

// PaymentAccountServer 处理管理后台全局支付账号池 CRUD 与产品支付渠道配置 HTTP 接口。
type PaymentAccountServer struct {
	service PaymentAccountService
}

// NewPaymentAccountServer 构造管理端支付账号与渠道配置 HTTP 处理器。
func NewPaymentAccountServer(service PaymentAccountService) *PaymentAccountServer {
	return &PaymentAccountServer{service: service}
}

// ListAccounts 分页查询平台级全局支付账号池列表。
func (s *PaymentAccountServer) ListAccounts(ctx *gin.Context) {
	page := parsePage(ctx)
	var filter model.AdminPaymentAccountListFilter
	if raw := strings.TrimSpace(ctx.Query("provider")); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil {
			filter.Provider = &v
		}
	}
	if raw := strings.TrimSpace(ctx.Query("status")); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil {
			filter.Status = &v
		}
	}
	filter.Keyword = strings.TrimSpace(ctx.Query("keyword"))
	items, total, err := s.service.ListAccounts(ctx.Request.Context(), filter, page)
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, map[string]any{"items": items, "total": total, "page": page.Page, "pageSize": page.PageSize}, "payment accounts fetched")
}

// ListOptions 查询启用中的支付账号轻量选项列表（供产品与套餐配置页下拉选用）。
func (s *PaymentAccountServer) ListOptions(ctx *gin.Context) {
	provider := 0
	if raw := strings.TrimSpace(ctx.Query("provider")); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil {
			provider = v
		}
	}
	items, err := s.service.ListEnabledOptions(ctx.Request.Context(), provider)
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, map[string]any{"items": items}, "payment account options fetched")
}

// CreateAccount 新增一条平台级全局支付账号。
func (s *PaymentAccountServer) CreateAccount(ctx *gin.Context) {
	var body paymentAccountSaveRequest
	if err := ctx.ShouldBindJSON(&body); err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_REQUEST", "请求参数格式错误")
		return
	}
	created, err := s.service.CreateAccount(ctx.Request.Context(), toPaymentAccountSaveInput(body))
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Created(ctx, created, "payment account created")
}

// UpdateAccount 更新指定 ID 的全局支付账号。
func (s *PaymentAccountServer) UpdateAccount(ctx *gin.Context) {
	id, err := strconv.Atoi(ctx.Param("id"))
	if err != nil || id <= 0 {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_ARGUMENT", "支付账号 ID 必须为正整数")
		return
	}
	var body paymentAccountSaveRequest
	if err := ctx.ShouldBindJSON(&body); err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_REQUEST", "请求参数格式错误")
		return
	}
	updated, err := s.service.UpdateAccount(ctx.Request.Context(), id, toPaymentAccountSaveInput(body))
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, updated, "payment account updated")
}

// DeleteAccount 删除指定 ID 的全局支付账号。
func (s *PaymentAccountServer) DeleteAccount(ctx *gin.Context) {
	id, err := strconv.Atoi(ctx.Param("id"))
	if err != nil || id <= 0 {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_ARGUMENT", "支付账号 ID 必须为正整数")
		return
	}
	if err := s.service.DeleteAccount(ctx.Request.Context(), id); err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, map[string]any{"deleted": true}, "payment account deleted")
}

// GetProductChannels 读取当前产品上下文下的支付渠道默认收单配置与渲染后链接预览。
func (s *PaymentAccountServer) GetProductChannels(ctx *gin.Context) {
	productCtx, ok := httpmw.GetProductContext(ctx)
	if !ok {
		httpx.Failure(ctx, http.StatusBadRequest, "MISSING_PRODUCT_CONTEXT", "缺少产品上下文")
		return
	}
	view, err := s.service.GetProductPaymentChannels(ctx.Request.Context(), productCtx.ID, productCtx.Key)
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, view, "product payment channels fetched")
}

// UpdateProductChannels 更新当前产品上下文下的支付渠道默认收单账号与模板配置。
func (s *PaymentAccountServer) UpdateProductChannels(ctx *gin.Context) {
	productCtx, ok := httpmw.GetProductContext(ctx)
	if !ok {
		httpx.Failure(ctx, http.StatusBadRequest, "MISSING_PRODUCT_CONTEXT", "缺少产品上下文")
		return
	}
	var body sharedmodel.PaymentChannelsSetting
	if err := ctx.ShouldBindJSON(&body); err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_REQUEST", "请求参数格式错误")
		return
	}
	var updatedBy *int
	if p := currentPrincipal(ctx); p.AdminID > 0 {
		id := p.AdminID
		updatedBy = &id
	}
	view, err := s.service.UpdateProductPaymentChannels(ctx.Request.Context(), productCtx.ID, productCtx.Key, body, updatedBy)
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, view, "product payment channels updated")
}

// toPaymentAccountSaveInput 将 HTTP 请求体转换为业务层保存入参。
func toPaymentAccountSaveInput(body paymentAccountSaveRequest) model.AdminPaymentAccountSaveInput {
	return model.AdminPaymentAccountSaveInput{
		Provider:            body.Provider,
		Code:                body.Code,
		Name:                body.Name,
		MchID:               body.MchID,
		AppID:               body.AppID,
		SignMode:            body.SignMode,
		IsSandbox:           body.IsSandbox,
		Status:              body.Status,
		Remark:              body.Remark,
		PrivateKey:          body.PrivateKey,
		AlipayPublicKey:     body.AlipayPublicKey,
		AppCert:             body.AppCert,
		AlipayPublicCert:    body.AlipayPublicCert,
		AlipayRootCert:      body.AlipayRootCert,
		WechatAPIV3Key:      body.WechatAPIV3Key,
		WechatSerialNo:      body.WechatSerialNo,
		WechatPublicKeyID:   body.WechatPublicKeyID,
		WechatPublicKey:     body.WechatPublicKey,
		WechatPlatformCert:  body.WechatPlatformCert,
		WechatMPSecret:      body.WechatMPSecret,
		WechatMiniAppSecret: body.WechatMiniAppSecret,
		WechatAppIDs:        body.WechatAppIDs,
		NotifyURLOverride:   body.NotifyURLOverride,
	}
}
