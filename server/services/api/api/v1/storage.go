package v1

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"project.com/pkg/httpx"
	"project.com/services/api/model"
	"project.com/services/common"
)

type uploadSignRequest struct {
	Category    string `json:"category"`
	ContentType string `json:"contentType"`
	Size        int64  `json:"size"`
}

// StorageServer 处理用户端对象存储客户端直传预签名 HTTP 请求。
type StorageServer struct {
	storage StorageService
}

// NewStorageServer 创建用户端对象存储直传签名 HTTP Handler。
func NewStorageServer(storage StorageService) *StorageServer {
	return &StorageServer{storage: storage}
}

// CreateUploadSign 为已登录用户签发限时对象存储 PUT 直传地址与规范对象 Key。
func (s *StorageServer) CreateUploadSign(ctx *gin.Context) {
	prod, ok := common.GetProductContext(ctx)
	if !ok {
		httpx.Failure(ctx, http.StatusBadRequest, "PRODUCT_KEY_REQUIRED", "请求头缺少产品标识 X-Product-Key")
		return
	}
	principal, authed := common.GetUserPrincipal(ctx)
	if !authed || principal.UserID <= 0 {
		httpx.Failure(ctx, http.StatusUnauthorized, "UNAUTHORIZED", "请先登录")
		return
	}
	var body uploadSignRequest
	if err := ctx.ShouldBindJSON(&body); err != nil {
		httpx.Failure(ctx, http.StatusBadRequest, "INVALID_REQUEST", "请求参数格式错误")
		return
	}
	res, err := s.storage.CreateUploadSign(ctx.Request.Context(), productTarget(prod), principal.UserID, model.UploadSignInput{
		Category:    body.Category,
		ContentType: body.ContentType,
		Size:        body.Size,
	})
	if err != nil {
		writeError(ctx, err)
		return
	}
	httpx.Success(ctx, res, "upload sign created")
}
