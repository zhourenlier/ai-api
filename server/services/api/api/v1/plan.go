package v1

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	sharedmodel "project.com/model"
	"project.com/pkg/httpmw"
	"project.com/pkg/httpx"
	"project.com/services/api/model"
)

type clientPlanPaymentConfigResponse struct {
	IOSProductID     string `json:"iosProductId,omitempty"`
	AndroidProductID string `json:"androidProductId,omitempty"`
	AutoRenew        bool   `json:"autoRenew,omitempty"`
}

type clientMembershipPlanInfoResponse struct {
	Version       int                     `json:"version"`
	Level         int                     `json:"level"`
	DurationUnit  string                  `json:"durationUnit"`
	DurationValue int                     `json:"durationValue"`
	BonusPoints   sharedmodel.PointAmount `json:"bonusPoints"`
}

type clientPointsPlanInfoResponse struct {
	Points          sharedmodel.PointAmount `json:"points"`
	BonusPoints     sharedmodel.PointAmount `json:"bonusPoints"`
	ExpireDays      int                     `json:"expireDays"`
	BonusExpireDays *int                    `json:"bonusExpireDays,omitempty"`
}

type clientPlanResponse struct {
	ID                 int                               `json:"id"`
	PlanType           int                               `json:"planType"`
	Code               string                            `json:"code"`
	Name               string                            `json:"name"`
	Subtitle           string                            `json:"subtitle"`
	Badge              string                            `json:"badge"`
	Currency           string                            `json:"currency"`
	PriceCents         int64                             `json:"priceCents"`
	OriginalPriceCents int64                             `json:"originalPriceCents"`
	SortOrder          int                               `json:"sortOrder"`
	PaymentConfig      clientPlanPaymentConfigResponse   `json:"paymentConfig"`
	MembershipInfo     *clientMembershipPlanInfoResponse `json:"membershipInfo,omitempty"`
	PointsInfo         *clientPointsPlanInfoResponse     `json:"pointsInfo,omitempty"`
	Params             map[string]any                    `json:"params"`
}

// PlanServer 处理客户端按类型获取启用套餐列表与查询唯一套餐详情的只读接口。
type PlanServer struct {
	plans PlanService
}

// NewPlanServer 创建用户端套餐只读 HTTP Handler。
func NewPlanServer(plans PlanService) *PlanServer {
	return &PlanServer{plans: plans}
}

// List 按必传查询参数 type（1=会员套餐, 2=积分套餐）返回当前产品的启用态套餐列表。
func (s *PlanServer) List(ctx *gin.Context) {
	prod, ok := httpmw.RequireProductContext(ctx)
	if !ok {
		return
	}
	rawType := strings.TrimSpace(ctx.Query("type"))
	planType, err := strconv.Atoi(rawType)
	if rawType == "" || err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_PLAN_TYPE", "查询参数 type 必填且需为整数（1=会员套餐, 2=积分套餐）")
		return
	}
	items, err := s.plans.ListByType(ctx.Request.Context(), model.ProductTarget{
		ID:        prod.ID,
		Key:       prod.Key,
		QueueMode: prod.QueueMode,
	}, planType)
	if err != nil {
		writeError(ctx, err)
		return
	}
	views := make([]clientPlanResponse, 0, len(items))
	for _, item := range items {
		views = append(views, toClientPlanResponse(item))
	}
	httpx.Success(ctx, struct {
		Items []clientPlanResponse `json:"items"`
	}{Items: views}, "plans loaded")
}

// Get 按路径参数 :id 返回当前产品下唯一启用态套餐详情，禁用或已软删除返回 404。
func (s *PlanServer) Get(ctx *gin.Context) {
	prod, ok := httpmw.RequireProductContext(ctx)
	if !ok {
		return
	}
	planID, err := strconv.Atoi(strings.TrimSpace(ctx.Param("id")))
	if err != nil || planID <= 0 {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_ARGUMENT", "套餐 ID 必须为正整数")
		return
	}
	item, err := s.plans.GetByID(ctx.Request.Context(), model.ProductTarget{
		ID:        prod.ID,
		Key:       prod.Key,
		QueueMode: prod.QueueMode,
	}, planID)
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, toClientPlanResponse(item), "plan loaded")
}

// toClientPlanResponse 将脱敏领域套餐对象转换为 C 端 HTTP 响应 DTO。
func toClientPlanResponse(item model.ClientPlan) clientPlanResponse {
	params := item.Params
	if params == nil {
		params = map[string]any{}
	}
	resp := clientPlanResponse{
		ID:                 item.ID,
		PlanType:           item.PlanType,
		Code:               item.Code,
		Name:               item.Name,
		Subtitle:           item.Subtitle,
		Badge:              item.Badge,
		Currency:           item.Currency,
		PriceCents:         item.PriceCents,
		OriginalPriceCents: item.OriginalPriceCents,
		SortOrder:          item.SortOrder,
		PaymentConfig: clientPlanPaymentConfigResponse{
			IOSProductID:     item.PaymentConfig.IOSProductID,
			AndroidProductID: item.PaymentConfig.AndroidProductID,
			AutoRenew:        item.PaymentConfig.AutoRenew,
		},
		Params: params,
	}
	if item.MembershipInfo != nil {
		resp.MembershipInfo = &clientMembershipPlanInfoResponse{
			Version:       item.MembershipInfo.Version,
			Level:         item.MembershipInfo.Level,
			DurationUnit:  item.MembershipInfo.DurationUnit,
			DurationValue: item.MembershipInfo.DurationValue,
			BonusPoints:   item.MembershipInfo.BonusPoints,
		}
	}
	if item.PointsInfo != nil {
		resp.PointsInfo = &clientPointsPlanInfoResponse{
			Points:          item.PointsInfo.Points,
			BonusPoints:     item.PointsInfo.BonusPoints,
			ExpireDays:      item.PointsInfo.ExpireDays,
			BonusExpireDays: item.PointsInfo.BonusExpireDays,
		}
	}
	return resp
}
