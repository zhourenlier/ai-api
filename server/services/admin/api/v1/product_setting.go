package v1

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"project.com/pkg/httpx"
	"project.com/services/admin/model"
	"project.com/services/common"
)

type productAuthSettingRequest struct {
	PasswordRegisterEnabled *bool `json:"passwordRegisterEnabled"`
	PasswordLoginEnabled    *bool `json:"passwordLoginEnabled"`
	MaxDevices              *int  `json:"maxDevices"`
}

type productAuthSettingResponse struct {
	PasswordRegisterEnabled bool `json:"passwordRegisterEnabled"`
	PasswordLoginEnabled    bool `json:"passwordLoginEnabled"`
	MaxDevices              int  `json:"maxDevices"`
}

// ProductSettingServer 处理管理端当前选中产品的用户认证与注册开关配置 HTTP 接口。
type ProductSettingServer struct {
	settings ProductSettingService
}

// NewProductSettingServer 创建管理端产品设置 HTTP Handler。
func NewProductSettingServer(settings ProductSettingService) *ProductSettingServer {
	return &ProductSettingServer{settings: settings}
}

// GetAuth 查询当前选中产品子库的注册/登录开关与设备上限配置。
func (s *ProductSettingServer) GetAuth(ctx *gin.Context) {
	prod, ok := common.GetProductContext(ctx)
	if !ok {
		httpx.Failure(ctx, http.StatusBadRequest, "PRODUCT_KEY_REQUIRED", "请求头缺少产品标识 X-Product-Key")
		return
	}
	item, err := s.settings.GetAuth(ctx.Request.Context(), prod.ID)
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, productAuthSettingView(item), "product auth setting loaded")
}

// UpdateAuth 修改当前选中产品子库的注册/登录开关与设备上限配置。
func (s *ProductSettingServer) UpdateAuth(ctx *gin.Context) {
	prod, ok := common.GetProductContext(ctx)
	if !ok {
		httpx.Failure(ctx, http.StatusBadRequest, "PRODUCT_KEY_REQUIRED", "请求头缺少产品标识 X-Product-Key")
		return
	}
	var body productAuthSettingRequest
	if err := ctx.ShouldBindJSON(&body); err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_REQUEST", "请求参数格式错误")
		return
	}
	current, err := s.settings.GetAuth(ctx.Request.Context(), prod.ID)
	if err != nil {
		writeError(ctx, err)
		return
	}
	if body.PasswordRegisterEnabled != nil {
		current.PasswordRegisterEnabled = *body.PasswordRegisterEnabled
	}
	if body.PasswordLoginEnabled != nil {
		current.PasswordLoginEnabled = *body.PasswordLoginEnabled
	}
	if body.MaxDevices != nil {
		current.MaxDevices = *body.MaxDevices
	}
	actor := principal(ctx)
	saved, err := s.settings.UpdateAuth(ctx.Request.Context(), prod.ID, current, actor.AdminID)
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, productAuthSettingView(saved), "product auth setting updated")
}

// productAuthSettingView 将产品认证配置领域模型转换为 HTTP 响应 DTO。
func productAuthSettingView(item model.ProductAuthSetting) productAuthSettingResponse {
	return productAuthSettingResponse{
		PasswordRegisterEnabled: item.PasswordRegisterEnabled,
		PasswordLoginEnabled:    item.PasswordLoginEnabled,
		MaxDevices:              item.MaxDevices,
	}
}
