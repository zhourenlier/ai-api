package model

// UploadSignInput 描述客户端申请对象存储直传预签名 PUT URL 的业务输入参数。
type UploadSignInput struct {
	Category    string
	ContentType string
	Size        int64
}

// UploadSignResult 描述返回给前端用于直传阿里云 OSS / 多云存储的签名载荷。
type UploadSignResult struct {
	Provider      string            `json:"provider"`
	ObjectKey     string            `json:"objectKey"`
	UploadURL     string            `json:"uploadUrl"`
	Method        string            `json:"method"`
	Headers       map[string]string `json:"headers"`
	ExpireSeconds int               `json:"expireSeconds"`
	CDNBaseURL    string            `json:"cdnBaseUrl"`
}
