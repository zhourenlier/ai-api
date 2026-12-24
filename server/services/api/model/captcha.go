package model

// SlideCaptchaChallenge 表示面向前端渲染的滑动拼图底图、滑块图与初始位置数据（严禁包含真实目标坐标）。
type SlideCaptchaChallenge struct {
	CaptchaID     string
	ImageBase64   string
	ThumbBase64   string
	TileX         int
	TileY         int
	TileWidth     int
	TileHeight    int
	MasterWidth   int
	MasterHeight  int
	ExpireSeconds int
}

// SlideCaptchaVerifyInput 表示客户端拖动拼图完成后提交的核验坐标与设备上下文。
type SlideCaptchaVerifyInput struct {
	CaptchaID  string
	X          int
	Y          int
	DeviceCode string
}

// SlideCaptchaVerifyResult 表示滑动拼图核验通过后签发的一次性短时效票据。
type SlideCaptchaVerifyResult struct {
	CaptchaTicket string
	ExpireSeconds int
}
