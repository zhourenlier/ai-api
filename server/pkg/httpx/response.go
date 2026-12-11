package httpx

import "github.com/gin-gonic/gin"

const RequestIDKey = "request_id"
const ResponseCodeKey = "response_code"

type Response struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	Data      any    `json:"data"`
	RequestID string `json:"requestId"`
}

func Success(ctx *gin.Context, data any, message string) {
	ctx.Set(ResponseCodeKey, "OK")
	requestID, _ := ctx.Get(RequestIDKey)
	requestIDValue, _ := requestID.(string)
	ctx.JSON(200, Response{Code: "OK", Message: message, Data: data, RequestID: requestIDValue})
}

func Failure(ctx *gin.Context, status int, code, message string) {
	ctx.Set(ResponseCodeKey, code)
	requestID, _ := ctx.Get(RequestIDKey)
	requestIDValue, _ := requestID.(string)
	ctx.JSON(status, Response{Code: code, Message: message, Data: nil, RequestID: requestIDValue})
}
