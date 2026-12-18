package v1

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"project.com/pkg/httpx"
	"project.com/services/api/model"
	"project.com/services/common"
)

type sourceEventReportRequest struct {
	Source    string `json:"source"`
	EventType int    `json:"eventType"`
}

type sourceEventReportResponse struct {
	MessageID  string `json:"messageId"`
	EventType  int    `json:"eventType"`
	DeviceCode string `json:"deviceCode"`
	Accepted   bool   `json:"accepted"`
}

// EventServer 处理客户端推广渠道闭环事件上报 HTTP 接口。
type EventServer struct {
	events EventService
}

// NewEventServer 创建客户端事件上报 HTTP Handler。
func NewEventServer(events EventService) *EventServer {
	return &EventServer{events: events}
}

// Report 接收客户端事件上报，自动读取经中间件校验（并可能由登录 Token 覆盖）的设备码并异步投递消费队列，返回 HTTP 202。
func (s *EventServer) Report(ctx *gin.Context) {
	prod, ok := common.GetProductContext(ctx)
	if !ok {
		httpx.Failure(ctx, http.StatusBadRequest, "PRODUCT_KEY_REQUIRED", "请求头缺少产品标识 X-Product-Key")
		return
	}
	deviceCode := common.GetDeviceCode(ctx)
	if deviceCode == "" {
		httpx.Failure(ctx, http.StatusBadRequest, "DEVICE_CODE_REQUIRED", "请求头缺少设备标识 X-Device-Code")
		return
	}
	var body sourceEventReportRequest
	if err := ctx.ShouldBindJSON(&body); err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_REQUEST", "请求参数格式错误")
		return
	}
	requestID, _ := ctx.Get(httpx.RequestIDKey)
	requestIDValue, _ := requestID.(string)
	result, err := s.events.Report(ctx.Request.Context(), model.ProductTarget{
		ID:        prod.ID,
		Key:       prod.Key,
		QueueMode: prod.QueueMode,
	}, model.SourceEventReportInput{
		Source:     body.Source,
		EventType:  body.EventType,
		DeviceCode: deviceCode,
		Os:         common.GetDeviceOs(ctx),
	}, requestIDValue)
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Accepted(ctx, sourceEventReportResponse{
		MessageID:  result.MessageID,
		EventType:  result.EventType,
		DeviceCode: result.DeviceCode,
		Accepted:   result.Accepted,
	}, "event accepted")
}
