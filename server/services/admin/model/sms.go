package model

import (
	"time"

	sharedmodel "project.com/model"
)

// ProductSMSSetting 为管理端产品级短信签名与场景模板覆盖领域模型别名，复用共享真相源。
type ProductSMSSetting = sharedmodel.SMSSetting

// ProductSMSSceneSetting 为单业务场景产品级短信覆盖配置别名。
type ProductSMSSceneSetting = sharedmodel.SMSSceneSetting

// ProductSMSScenesSetting 为全场景产品级短信覆盖配置别名。
type ProductSMSScenesSetting = sharedmodel.SMSScenesSetting

// SMSSendLogFilter 描述管理端分页筛选 sms_send_logs 的查询条件。
type SMSSendLogFilter struct {
	Phone     string
	Scene     string
	Status    *int
	Provider  string
	MessageID string
	StartAt   *time.Time
	EndAt     *time.Time
}

// SMSSendLog 描述管理端展示的单条脱敏短信发送流水（phone 恒经脱敏返回，绝无验证码明文）。
type SMSSendLog struct {
	ID                int
	MessageID         string
	CorrelationID     string
	Phone             string
	Scene             string
	Provider          string
	SignName          string
	TemplateID        string
	Status            int
	RetryCount        int
	DurationMS        int64
	ProviderRequestID string
	ProviderSerialNo  string
	ErrorCode         string
	ErrorMessage      string
	CreatedAt         time.Time
}

// GlobalSMSDefaultsView 描述管理端只读展示的全局默认短信通道、签名与场景模板（严禁包含 AK/SK）。
type GlobalSMSDefaultsView struct {
	Provider string
	SignName string
	Scenes   ProductSMSScenesSetting
}

// EffectiveSMSSceneView 描述产品覆盖与全局默认合并后的最终生效签名与模板编码。
type EffectiveSMSSceneView struct {
	SignName   string
	TemplateID string
}

// EffectiveSMSScenesView 聚合 login 与 bind 场景合并后的最终生效短信配置。
type EffectiveSMSScenesView struct {
	Login EffectiveSMSSceneView
	Bind  EffectiveSMSSceneView
}

// ProductSMSSettingDetail 聚合当前产品短信覆盖配置、全局只读默认配置及实时合并后的生效视图。
type ProductSMSSettingDetail struct {
	Product   ProductSMSSetting
	Global    GlobalSMSDefaultsView
	Effective EffectiveSMSScenesView
}
