package v1

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"project.com/pkg/httpmw"
	"project.com/pkg/httpx"
	"project.com/services/admin/model"
)

type smsSceneSettingPatch struct {
	TemplateID *string `json:"templateId"`
	SignName   *string `json:"signName"`
}

type smsScenesSettingPatch struct {
	Login *smsSceneSettingPatch `json:"login"`
	Bind  *smsSceneSettingPatch `json:"bind"`
}

type productSMSSettingUpdateRequest struct {
	SignName *string                `json:"signName"`
	Scenes   *smsScenesSettingPatch `json:"scenes"`
}

type smsSendLogResponse struct {
	ID                int       `json:"id"`
	MessageID         string    `json:"messageId"`
	CorrelationID     string    `json:"correlationId"`
	Phone             string    `json:"phone"`
	Scene             string    `json:"scene"`
	Provider          string    `json:"provider"`
	SignName          string    `json:"signName"`
	TemplateID        string    `json:"templateId"`
	Status            int       `json:"status"`
	RetryCount        int       `json:"retryCount"`
	DurationMS        int64     `json:"durationMs"`
	ProviderRequestID string    `json:"providerRequestId"`
	ProviderSerialNo  string    `json:"providerSerialNo"`
	ErrorCode         string    `json:"errorCode"`
	ErrorMessage      string    `json:"errorMessage"`
	CreatedAt         time.Time `json:"createdAt"`
}

type smsSceneSettingResponse struct {
	TemplateID string `json:"templateId"`
	SignName   string `json:"signName"`
}

type smsScenesSettingResponse struct {
	Login smsSceneSettingResponse `json:"login"`
	Bind  smsSceneSettingResponse `json:"bind"`
}

type productSMSSettingResponse struct {
	SignName string                   `json:"signName"`
	Scenes   smsScenesSettingResponse `json:"scenes"`
}

type globalSMSDefaultsResponse struct {
	Provider string                   `json:"provider"`
	SignName string                   `json:"signName"`
	Scenes   smsScenesSettingResponse `json:"scenes"`
}

type effectiveSMSSceneResponse struct {
	SignName   string `json:"signName"`
	TemplateID string `json:"templateId"`
}

type effectiveSMSScenesResponse struct {
	Login effectiveSMSSceneResponse `json:"login"`
	Bind  effectiveSMSSceneResponse `json:"bind"`
}

type productSMSSettingDetailResponse struct {
	Product   productSMSSettingResponse  `json:"product"`
	Global    globalSMSDefaultsResponse  `json:"global"`
	Effective effectiveSMSScenesResponse `json:"effective"`
}

// SMSServer 处理管理端当前选中产品的短信发送记录查询与产品级短信签名/模板覆盖配置接口。
type SMSServer struct {
	sms SMSService
}

// NewSMSServer 创建管理端短信记录与配置 HTTP Handler。
func NewSMSServer(sms SMSService) *SMSServer {
	return &SMSServer{sms: sms}
}

// ListLogs 分页查询当前产品的脱敏短信发送流水，支持手机号、场景、状态、通道、消息 ID 与时间区间筛选。
func (s *SMSServer) ListLogs(ctx *gin.Context) {
	prod, ok := httpmw.RequireProductContext(ctx)
	if !ok {
		return
	}
	filter, errCode, errMsg := parseSMSSendLogFilter(ctx)
	if errCode != "" {
		httpx.Failure(ctx, http.StatusBadRequest, errCode, errMsg)
		return
	}
	currentPage := page(ctx)
	items, total, err := s.sms.ListLogs(ctx.Request.Context(), prod.ID, filter, currentPage)
	if err != nil {
		writeError(ctx, err)
		return
	}
	views := make([]smsSendLogResponse, 0, len(items))
	for _, item := range items {
		views = append(views, smsSendLogView(item))
	}
	httpx.Success(ctx, pageResponse[smsSendLogResponse]{
		Items:    views,
		Total:    total,
		Page:     currentPage.Page,
		PageSize: currentPage.PageSize,
	}, "sms logs loaded")
}

// GetSetting 查询当前产品的短信签名与场景模板覆盖配置，并附带全局只读默认值与合并后生效结果。
func (s *SMSServer) GetSetting(ctx *gin.Context) {
	prod, ok := httpmw.RequireProductContext(ctx)
	if !ok {
		return
	}
	detail, err := s.sms.GetSetting(ctx.Request.Context(), prod.ID)
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, productSMSSettingDetailView(detail), "product sms setting loaded")
}

// UpdateSetting 更新当前产品的短信签名与场景模板覆盖（空串清除覆盖回退全局），同时刷新 Redis 缓存。
func (s *SMSServer) UpdateSetting(ctx *gin.Context) {
	prod, ok := httpmw.RequireProductContext(ctx)
	if !ok {
		return
	}
	var body productSMSSettingUpdateRequest
	if err := ctx.ShouldBindJSON(&body); err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_REQUEST", "请求参数格式错误")
		return
	}
	current, err := s.sms.GetSetting(ctx.Request.Context(), prod.ID)
	if err != nil {
		writeError(ctx, err)
		return
	}
	next := applyProductSMSSettingPatch(current.Product, body)
	actor := principal(ctx)
	saved, err := s.sms.UpdateSetting(ctx.Request.Context(), prod.ID, next, actor.AdminID)
	if err != nil {
		writeError(ctx, err)
		return
	}
	ctx.Set(auditTargetIDKey, strconv.Itoa(prod.ID))
	httpx.Success(ctx, productSMSSettingDetailView(saved), "product sms setting updated")
}

// applyProductSMSSettingPatch 将 PATCH 请求中的显式字段合并到当前产品短信覆盖设置中。
func applyProductSMSSettingPatch(current model.ProductSMSSetting, patch productSMSSettingUpdateRequest) model.ProductSMSSetting {
	if patch.SignName != nil {
		current.SignName = *patch.SignName
	}
	if patch.Scenes != nil {
		if patch.Scenes.Login != nil {
			if patch.Scenes.Login.TemplateID != nil {
				current.Scenes.Login.TemplateID = *patch.Scenes.Login.TemplateID
			}
			if patch.Scenes.Login.SignName != nil {
				current.Scenes.Login.SignName = *patch.Scenes.Login.SignName
			}
		}
		if patch.Scenes.Bind != nil {
			if patch.Scenes.Bind.TemplateID != nil {
				current.Scenes.Bind.TemplateID = *patch.Scenes.Bind.TemplateID
			}
			if patch.Scenes.Bind.SignName != nil {
				current.Scenes.Bind.SignName = *patch.Scenes.Bind.SignName
			}
		}
	}
	return current
}

// parseSMSSendLogFilter 解析并校验短信发送流水列表查询参数。
func parseSMSSendLogFilter(ctx *gin.Context) (model.SMSSendLogFilter, string, string) {
	statusFilter, err := parseOptionalNonNegativeInt(ctx.Query("status"))
	if err != nil {
		return model.SMSSendLogFilter{}, "INVALID_SMS_STATUS", "status 必须为有效整数（1/2/3）"
	}
	startAt, err := parseOptionalRFC3339(ctx.Query("startAt"))
	if err != nil {
		return model.SMSSendLogFilter{}, "INVALID_DATE", "startAt 必须为 RFC3339 时间格式"
	}
	endAt, err := parseOptionalRFC3339(ctx.Query("endAt"))
	if err != nil {
		return model.SMSSendLogFilter{}, "INVALID_DATE", "endAt 必须为 RFC3339 时间格式"
	}
	return model.SMSSendLogFilter{
		Phone:     strings.TrimSpace(ctx.Query("phone")),
		Scene:     strings.TrimSpace(ctx.Query("scene")),
		Status:    statusFilter,
		Provider:  strings.TrimSpace(ctx.Query("provider")),
		MessageID: strings.TrimSpace(ctx.Query("messageId")),
		StartAt:   startAt,
		EndAt:     endAt,
	}, "", ""
}

// smsSendLogView 将领域短信发送流水模型转换为 HTTP 响应 DTO。
func smsSendLogView(item model.SMSSendLog) smsSendLogResponse {
	return smsSendLogResponse{
		ID:                item.ID,
		MessageID:         item.MessageID,
		CorrelationID:     item.CorrelationID,
		Phone:             item.Phone,
		Scene:             item.Scene,
		Provider:          item.Provider,
		SignName:          item.SignName,
		TemplateID:        item.TemplateID,
		Status:            item.Status,
		RetryCount:        item.RetryCount,
		DurationMS:        item.DurationMS,
		ProviderRequestID: item.ProviderRequestID,
		ProviderSerialNo:  item.ProviderSerialNo,
		ErrorCode:         item.ErrorCode,
		ErrorMessage:      item.ErrorMessage,
		CreatedAt:         item.CreatedAt,
	}
}

// productSMSSettingDetailView 将产品短信覆盖与全局默认配置详情转换为 HTTP 响应 DTO。
func productSMSSettingDetailView(detail model.ProductSMSSettingDetail) productSMSSettingDetailResponse {
	return productSMSSettingDetailResponse{
		Product: productSMSSettingResponse{
			SignName: detail.Product.SignName,
			Scenes: smsScenesSettingResponse{
				Login: smsSceneSettingResponse{
					TemplateID: detail.Product.Scenes.Login.TemplateID,
					SignName:   detail.Product.Scenes.Login.SignName,
				},
				Bind: smsSceneSettingResponse{
					TemplateID: detail.Product.Scenes.Bind.TemplateID,
					SignName:   detail.Product.Scenes.Bind.SignName,
				},
			},
		},
		Global: globalSMSDefaultsResponse{
			Provider: detail.Global.Provider,
			SignName: detail.Global.SignName,
			Scenes: smsScenesSettingResponse{
				Login: smsSceneSettingResponse{
					TemplateID: detail.Global.Scenes.Login.TemplateID,
					SignName:   detail.Global.Scenes.Login.SignName,
				},
				Bind: smsSceneSettingResponse{
					TemplateID: detail.Global.Scenes.Bind.TemplateID,
					SignName:   detail.Global.Scenes.Bind.SignName,
				},
			},
		},
		Effective: effectiveSMSScenesResponse{
			Login: effectiveSMSSceneResponse{
				SignName:   detail.Effective.Login.SignName,
				TemplateID: detail.Effective.Login.TemplateID,
			},
			Bind: effectiveSMSSceneResponse{
				SignName:   detail.Effective.Bind.SignName,
				TemplateID: detail.Effective.Bind.TemplateID,
			},
		},
	}
}
