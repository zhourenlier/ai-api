package v1

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"project.com/pkg/httpx"
	"project.com/services/admin/model"
	"project.com/services/common"
)

// OAuthAppService 定义管理端第三方主体、应用账号池与产品选用配置的业务接口。
type OAuthAppService interface {
	ListSubjects(ctx context.Context, filter model.OAuthSubjectFilter) ([]model.OAuthSubjectItem, error)
	CreateSubject(ctx context.Context, input model.CreateOAuthSubjectInput) (model.OAuthSubjectItem, error)
	UpdateSubject(ctx context.Context, id int, input model.UpdateOAuthSubjectInput) (model.OAuthSubjectItem, error)
	DeleteSubject(ctx context.Context, id int) error
	ListApps(ctx context.Context, filter model.OAuthAppFilter) ([]model.OAuthAppItem, error)
	ListOptions(ctx context.Context) (model.OAuthAppOptions, error)
	CreateApp(ctx context.Context, input model.CreateOAuthAppInput) (model.OAuthAppItem, error)
	UpdateApp(ctx context.Context, id int, input model.UpdateOAuthAppInput) (model.OAuthAppItem, error)
	DeleteApp(ctx context.Context, id int) error
	GetProductSetting(ctx context.Context, productID int) (model.ProductOAuthSetting, error)
	UpdateProductSetting(ctx context.Context, productID int, updatedBy int, inputs []model.ProductOAuthAppBindingInput) (model.ProductOAuthSetting, error)
}

// OAuthAppServer 处理管理端第三方登录账号池与产品选用配置的 HTTP 请求。
type OAuthAppServer struct {
	service OAuthAppService
}

// NewOAuthAppServer 创建管理端第三方登录配置 HTTP Handler。
func NewOAuthAppServer(service OAuthAppService) *OAuthAppServer {
	return &OAuthAppServer{service: service}
}

type oauthSubjectCreateRequest struct {
	Provider int    `json:"provider"`
	Name     string `json:"name"`
	Status   *int   `json:"status"`
	Remark   string `json:"remark"`
}

type oauthSubjectUpdateRequest struct {
	Name   *string `json:"name"`
	Status *int    `json:"status"`
	Remark *string `json:"remark"`
}

type oauthAppCreateRequest struct {
	Provider  int                       `json:"provider"`
	AppType   int                       `json:"appType"`
	SubjectID *int                      `json:"subjectId"`
	Name      string                    `json:"name"`
	AppID     string                    `json:"appId"`
	Config    model.OAuthAppConfigInput `json:"config"`
	Status    *int                      `json:"status"`
	Remark    string                    `json:"remark"`
}

type oauthAppUpdateRequest struct {
	SubjectID    *int                       `json:"subjectId"`
	ClearSubject bool                       `json:"clearSubject"`
	Name         *string                    `json:"name"`
	AppID        *string                    `json:"appId"`
	Config       *model.OAuthAppConfigInput `json:"config"`
	Status       *int                       `json:"status"`
	Remark       *string                    `json:"remark"`
}

type productOAuthSettingUpdateRequest struct {
	Items []model.ProductOAuthAppBindingInput `json:"items"`
}

// ListSubjects 按平台、状态与关键字查询开放平台主体列表。
func (s *OAuthAppServer) ListSubjects(ctx *gin.Context) {
	filter := model.OAuthSubjectFilter{Keyword: strings.TrimSpace(ctx.Query("keyword"))}
	if v, ok, err := parseOptionalQueryInt(ctx.Query("provider")); err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_REQUEST", "provider 参数格式错误")
		return
	} else if ok {
		filter.Provider = &v
	}
	if v, ok, err := parseOptionalQueryInt(ctx.Query("status")); err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_REQUEST", "status 参数格式错误")
		return
	} else if ok {
		filter.Status = &v
	}
	items, err := s.service.ListSubjects(ctx.Request.Context(), filter)
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, map[string]any{"items": items}, "oauth subjects loaded")
}

// CreateSubject 新增第三方开放平台开发者主体。
func (s *OAuthAppServer) CreateSubject(ctx *gin.Context) {
	var body oauthSubjectCreateRequest
	if err := ctx.ShouldBindJSON(&body); err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_REQUEST", "请求参数格式错误")
		return
	}
	item, err := s.service.CreateSubject(ctx.Request.Context(), model.CreateOAuthSubjectInput{
		Provider: body.Provider,
		Name:     body.Name,
		Status:   body.Status,
		Remark:   body.Remark,
	})
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Created(ctx, item, "oauth subject created")
}

// UpdateSubject 编辑指定的开放平台主体。
func (s *OAuthAppServer) UpdateSubject(ctx *gin.Context) {
	id, ok := parseOAuthIDParam(ctx)
	if !ok {
		return
	}
	var body oauthSubjectUpdateRequest
	if err := ctx.ShouldBindJSON(&body); err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_REQUEST", "请求参数格式错误")
		return
	}
	item, err := s.service.UpdateSubject(ctx.Request.Context(), id, model.UpdateOAuthSubjectInput{
		Name:   body.Name,
		Status: body.Status,
		Remark: body.Remark,
	})
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, item, "oauth subject updated")
}

// DeleteSubject 删除未被应用引用的开放平台主体。
func (s *OAuthAppServer) DeleteSubject(ctx *gin.Context) {
	id, ok := parseOAuthIDParam(ctx)
	if !ok {
		return
	}
	if err := s.service.DeleteSubject(ctx.Request.Context(), id); err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, nil, "oauth subject deleted")
}

// ListApps 按平台、终端形态、主体与状态查询全局第三方应用账号池列表。
func (s *OAuthAppServer) ListApps(ctx *gin.Context) {
	filter := model.OAuthAppFilter{Keyword: strings.TrimSpace(ctx.Query("keyword"))}
	if v, ok, err := parseOptionalQueryInt(ctx.Query("provider")); err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_REQUEST", "provider 参数格式错误")
		return
	} else if ok {
		filter.Provider = &v
	}
	if v, ok, err := parseOptionalQueryInt(ctx.Query("appType")); err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_REQUEST", "appType 参数格式错误")
		return
	} else if ok {
		filter.AppType = &v
	}
	if v, ok, err := parseOptionalQueryInt(ctx.Query("subjectId")); err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_REQUEST", "subjectId 参数格式错误")
		return
	} else if ok {
		filter.SubjectID = &v
	}
	if v, ok, err := parseOptionalQueryInt(ctx.Query("status")); err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_REQUEST", "status 参数格式错误")
		return
	} else if ok {
		filter.Status = &v
	}
	items, err := s.service.ListApps(ctx.Request.Context(), filter)
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, map[string]any{"items": items}, "oauth apps loaded")
}

// ListOptions 返回全部启用中的主体与第三方应用账号，供产品设置页下拉选择。
func (s *OAuthAppServer) ListOptions(ctx *gin.Context) {
	options, err := s.service.ListOptions(ctx.Request.Context())
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, options, "oauth app options loaded")
}

// CreateApp 新增全局第三方登录应用账号。
func (s *OAuthAppServer) CreateApp(ctx *gin.Context) {
	var body oauthAppCreateRequest
	if err := ctx.ShouldBindJSON(&body); err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_REQUEST", "请求参数格式错误")
		return
	}
	item, err := s.service.CreateApp(ctx.Request.Context(), model.CreateOAuthAppInput{
		Provider:  body.Provider,
		AppType:   body.AppType,
		SubjectID: body.SubjectID,
		Name:      body.Name,
		AppID:     body.AppID,
		Config:    body.Config,
		Status:    body.Status,
		Remark:    body.Remark,
	})
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Created(ctx, item, "oauth app created")
}

// UpdateApp 编辑指定的第三方登录应用账号配置。
func (s *OAuthAppServer) UpdateApp(ctx *gin.Context) {
	id, ok := parseOAuthIDParam(ctx)
	if !ok {
		return
	}
	var body oauthAppUpdateRequest
	if err := ctx.ShouldBindJSON(&body); err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_REQUEST", "请求参数格式错误")
		return
	}
	item, err := s.service.UpdateApp(ctx.Request.Context(), id, model.UpdateOAuthAppInput{
		SubjectID:    body.SubjectID,
		ClearSubject: body.ClearSubject,
		Name:         body.Name,
		AppID:        body.AppID,
		Config:       body.Config,
		Status:       body.Status,
		Remark:       body.Remark,
	})
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, item, "oauth app updated")
}

// DeleteApp 删除未被产品引用的第三方登录应用账号。
func (s *OAuthAppServer) DeleteApp(ctx *gin.Context) {
	id, ok := parseOAuthIDParam(ctx)
	if !ok {
		return
	}
	if err := s.service.DeleteApp(ctx.Request.Context(), id); err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, nil, "oauth app deleted")
}

// GetProductSetting 查询当前所选产品的第三方登录应用选用配置。
func (s *OAuthAppServer) GetProductSetting(ctx *gin.Context) {
	prod, ok := common.GetProductContext(ctx)
	if !ok {
		httpx.Failure(ctx, http.StatusBadRequest, "PRODUCT_KEY_REQUIRED", "请求头缺少产品标识 X-Product-Key")
		return
	}
	setting, err := s.service.GetProductSetting(ctx.Request.Context(), prod.ID)
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, setting, "product oauth setting loaded")
}

// UpdateProductSetting 保存当前所选产品的第三方登录应用选用配置。
func (s *OAuthAppServer) UpdateProductSetting(ctx *gin.Context) {
	prod, ok := common.GetProductContext(ctx)
	if !ok {
		httpx.Failure(ctx, http.StatusBadRequest, "PRODUCT_KEY_REQUIRED", "请求头缺少产品标识 X-Product-Key")
		return
	}
	var body productOAuthSettingUpdateRequest
	if err := ctx.ShouldBindJSON(&body); err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_REQUEST", "请求参数格式错误")
		return
	}
	actor := principal(ctx)
	setting, err := s.service.UpdateProductSetting(ctx.Request.Context(), prod.ID, actor.AdminID, body.Items)
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, setting, "product oauth setting updated")
}

// parseOAuthIDParam 解析路径参数 :id 并校验其为正整数。
func parseOAuthIDParam(ctx *gin.Context) (int, bool) {
	id, err := strconv.Atoi(strings.TrimSpace(ctx.Param("id")))
	if err != nil || id <= 0 {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_ID", "id 参数必须为正整数")
		return 0, false
	}
	return id, true
}

// parseOptionalQueryInt 解析可选整数查询参数，空字符串返回 (0, false, nil)。
func parseOptionalQueryInt(raw string) (int, bool, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return 0, false, nil
	}
	v, err := strconv.Atoi(trimmed)
	if err != nil {
		return 0, false, err
	}
	return v, true, nil
}
