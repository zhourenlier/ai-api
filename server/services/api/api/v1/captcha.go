package v1

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"project.com/pkg/httpx"
	"project.com/services/api/model"
	"project.com/services/common"
)

type slideCaptchaChallengeResponse struct {
	CaptchaID     string `json:"captchaId"`
	ImageBase64   string `json:"imageBase64"`
	ThumbBase64   string `json:"thumbBase64"`
	TileX         int    `json:"tileX"`
	TileY         int    `json:"tileY"`
	TileWidth     int    `json:"tileWidth"`
	TileHeight    int    `json:"tileHeight"`
	MasterWidth   int    `json:"masterWidth"`
	MasterHeight  int    `json:"masterHeight"`
	ExpireSeconds int    `json:"expireSeconds"`
}

type slideCaptchaVerifyRequest struct {
	CaptchaID string `json:"captchaId"`
	X         int    `json:"x"`
	Y         int    `json:"y"`
}

type slideCaptchaVerifyResponse struct {
	CaptchaTicket string `json:"captchaTicket"`
	ExpireSeconds int    `json:"expireSeconds"`
}

// CaptchaServer 处理用户端滑动拼图验证码生成与坐标核验 HTTP 接口。
type CaptchaServer struct{ captcha CaptchaService }

// NewCaptchaServer 创建用户端滑动拼图验证码 HTTP Handler。
func NewCaptchaServer(captcha CaptchaService) *CaptchaServer {
	return &CaptchaServer{captcha: captcha}
}

// CreateSlide 生成滑动拼图验证码底图与拼图块，并将目标坐标写入 Redis 绑定当前产品与设备。
func (s *CaptchaServer) CreateSlide(ctx *gin.Context) {
	prod, ok := common.GetProductContext(ctx)
	if !ok {
		httpx.Failure(ctx, http.StatusBadRequest, "PRODUCT_KEY_REQUIRED", "请求头缺少产品标识 X-Product-Key")
		return
	}
	res, err := s.captcha.CreateSlide(ctx.Request.Context(), productTarget(prod), common.GetDeviceCode(ctx))
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, slideCaptchaChallengeResponse{
		CaptchaID:     res.CaptchaID,
		ImageBase64:   res.ImageBase64,
		ThumbBase64:   res.ThumbBase64,
		TileX:         res.TileX,
		TileY:         res.TileY,
		TileWidth:     res.TileWidth,
		TileHeight:    res.TileHeight,
		MasterWidth:   res.MasterWidth,
		MasterHeight:  res.MasterHeight,
		ExpireSeconds: res.ExpireSeconds,
	}, "slide captcha generated")
}

// VerifySlide 核验客户端提交的滑动拼图坐标，验证通过后返回一次性短时效票据 captchaTicket。
func (s *CaptchaServer) VerifySlide(ctx *gin.Context) {
	prod, ok := common.GetProductContext(ctx)
	if !ok {
		httpx.Failure(ctx, http.StatusBadRequest, "PRODUCT_KEY_REQUIRED", "请求头缺少产品标识 X-Product-Key")
		return
	}
	var body slideCaptchaVerifyRequest
	if err := ctx.ShouldBindJSON(&body); err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_REQUEST", "请求参数格式错误")
		return
	}
	res, err := s.captcha.VerifySlide(ctx.Request.Context(), productTarget(prod), model.SlideCaptchaVerifyInput{
		CaptchaID:  body.CaptchaID,
		X:          body.X,
		Y:          body.Y,
		DeviceCode: common.GetDeviceCode(ctx),
	})
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, slideCaptchaVerifyResponse{
		CaptchaTicket: res.CaptchaTicket,
		ExpireSeconds: res.ExpireSeconds,
	}, "slide captcha verified")
}
