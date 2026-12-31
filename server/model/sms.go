package model

import "strings"

const (
	// SmsSceneLogin 表示手机号验证码登录短信场景。
	SmsSceneLogin = "login"
	// SmsSceneBind 表示用户绑定或换绑手机号短信场景。
	SmsSceneBind = "bind"
)

var validSmsScenes = map[string]string{
	SmsSceneLogin: "手机号登录",
	SmsSceneBind:  "绑定手机号",
}

// IsValidSmsScene 校验短信业务场景类型是否属于受支持的白名单枚举。
func IsValidSmsScene(scene string) bool {
	_, ok := validSmsScenes[strings.ToLower(strings.TrimSpace(scene))]
	return ok
}

// ValidateSmsScene 清洗并校验短信业务场景类型，合法时返回标准化小写场景名，否则返回中文错误提示。
func ValidateSmsScene(raw string) (string, string) {
	scene := strings.ToLower(strings.TrimSpace(raw))
	if _, ok := validSmsScenes[scene]; !ok {
		return "", "不支持的短信业务类型，仅支持 login 或 bind"
	}
	return scene, ""
}

// SmsSceneLabel 返回短信业务场景对应的中文名称，未知值返回未知场景。
func SmsSceneLabel(scene string) string {
	if label, ok := validSmsScenes[strings.ToLower(strings.TrimSpace(scene))]; ok {
		return label
	}
	return "未知场景"
}

// ValidateSmsIdempotencyKey 校验可选短信发送幂等键（空串表示未传，非空时长度限制 1~64 字符）。
func ValidateSmsIdempotencyKey(raw string) (string, string) {
	cleaned := strings.TrimSpace(raw)
	if cleaned == "" {
		return "", ""
	}
	if len(cleaned) > 64 {
		return "", "幂等键长度不能超过 64 字符"
	}
	return cleaned, ""
}

// ResolveSMSSignAndTemplate 按“产品场景 → 产品默认 → 全局场景 → 全局默认”签名优先级与“产品场景 → 全局场景”模板优先级计算生效配置。
func ResolveSMSSignAndTemplate(
	globalSignName string,
	globalSceneSignName string,
	globalSceneTemplateID string,
	productSetting SMSSetting,
	scene string,
) (signName, templateID string) {
	normalized := NormalizeSMSSetting(productSetting)
	var prodScene SMSSceneSetting
	switch strings.ToLower(strings.TrimSpace(scene)) {
	case SmsSceneLogin:
		prodScene = normalized.Scenes.Login
	case SmsSceneBind:
		prodScene = normalized.Scenes.Bind
	}
	for _, candidate := range []string{
		prodScene.SignName,
		normalized.SignName,
		strings.TrimSpace(globalSceneSignName),
		strings.TrimSpace(globalSignName),
	} {
		if candidate != "" {
			signName = candidate
			break
		}
	}
	for _, candidate := range []string{
		prodScene.TemplateID,
		strings.TrimSpace(globalSceneTemplateID),
	} {
		if candidate != "" {
			templateID = candidate
			break
		}
	}
	return signName, templateID
}
