# Common HTTP Handler 层 (`server/services/common/api/v1`)

## 职责

仅负责 HTTP 请求参数提取、原始报文与请求头读取、轻量支付页模板渲染与第三方协议响应输出，通过窄接口调用 `internal/biz`。
