package model

import "strings"

const (
	// EmailSceneLogin 表示邮箱验证码登录与未注册自动注册场景。
	EmailSceneLogin = "login"
	// EmailSceneBind 表示已登录用户绑定或换绑邮箱场景。
	EmailSceneBind = "bind"
)

var validEmailScenes = map[string]string{
	EmailSceneLogin: "邮箱登录",
	EmailSceneBind:  "绑定邮箱",
}

// IsValidEmailScene 校验邮件业务场景类型是否属于受支持的白名单枚举。
func IsValidEmailScene(scene string) bool {
	_, ok := validEmailScenes[strings.ToLower(strings.TrimSpace(scene))]
	return ok
}

// ValidateEmailScene 清洗并校验邮件业务场景类型，合法时返回标准化小写场景名，否则返回中文错误提示。
func ValidateEmailScene(raw string) (string, string) {
	scene := strings.ToLower(strings.TrimSpace(raw))
	if _, ok := validEmailScenes[scene]; !ok {
		return "", "不支持的邮件业务类型，仅支持 login 或 bind"
	}
	return scene, ""
}

// EmailSceneLabel 返回邮件业务场景对应的中文名称，未知值返回未知场景。
func EmailSceneLabel(scene string) string {
	if label, ok := validEmailScenes[strings.ToLower(strings.TrimSpace(scene))]; ok {
		return label
	}
	return "未知场景"
}

// ValidateEmailIdempotencyKey 校验可选邮件发送幂等键（空串表示未传，非空时长度限制 1~64 字符）。
func ValidateEmailIdempotencyKey(raw string) (string, string) {
	cleaned := strings.TrimSpace(raw)
	if cleaned == "" {
		return "", ""
	}
	if len(cleaned) > 64 {
		return "", "幂等键长度不能超过 64 字符"
	}
	return cleaned, ""
}
