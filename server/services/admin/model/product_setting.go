package model

import sharedmodel "project.com/model"

// ProductAuthSetting 描述管理端读写单个产品子库认证与注册开关设置的领域模型。
type ProductAuthSetting = sharedmodel.AuthSetting

// DefaultProductAuthSetting 返回默认产品认证开关配置。
func DefaultProductAuthSetting() ProductAuthSetting {
	return sharedmodel.DefaultAuthSetting()
}

// ValidateProductAuthSetting 校验管理端提交的产品认证配置。
func ValidateProductAuthSetting(setting ProductAuthSetting) string {
	return sharedmodel.ValidateAuthSetting(setting)
}
