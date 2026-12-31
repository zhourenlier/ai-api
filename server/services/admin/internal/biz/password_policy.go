package biz

import (
	"fmt"
	"time"
	"unicode"

	"project.com/conf"
	"project.com/services/admin/model"
)

// validateAdminPassword 按配置策略校验管理员密码最小长度与字符类别（大小写、数字、特殊字符）要求。
func validateAdminPassword(policy conf.AdminPasswordPolicy, password string) error {
	minLen := policy.MinLength
	if minLen < 12 {
		minLen = 12
	}
	if len(password) < minLen {
		return model.NewError(model.ErrorInvalid, "INVALID_PASSWORD", fmt.Sprintf("密码长度至少 %d 位", minLen))
	}
	minClasses := policy.MinCharClasses
	if minClasses <= 0 {
		minClasses = 3
	}
	if minClasses > 4 {
		minClasses = 4
	}
	var hasUpper, hasLower, hasDigit, hasSpecial bool
	for _, r := range password {
		switch {
		case unicode.IsUpper(r):
			hasUpper = true
		case unicode.IsLower(r):
			hasLower = true
		case unicode.IsDigit(r):
			hasDigit = true
		default:
			hasSpecial = true
		}
	}
	classes := 0
	for _, ok := range []bool{hasUpper, hasLower, hasDigit, hasSpecial} {
		if ok {
			classes++
		}
	}
	if classes < minClasses {
		return model.NewError(model.ErrorInvalid, "INVALID_PASSWORD", fmt.Sprintf("密码至少需包含大写字母、小写字母、数字、特殊字符中的 %d 类", minClasses))
	}
	return nil
}

// computePasswordAge 计算管理员密码距离上次修改的天数及是否触发定期修改提醒（maxAgeDays<=0 时关闭提醒）。
func computePasswordAge(changedAt *time.Time, createdAt time.Time, maxAgeDays int, now time.Time) (int, bool) {
	ref := createdAt
	if changedAt != nil && !changedAt.IsZero() {
		ref = *changedAt
	}
	if ref.IsZero() {
		return 0, false
	}
	days := int(now.Sub(ref).Hours() / 24)
	if days < 0 {
		days = 0
	}
	if maxAgeDays <= 0 {
		return days, false
	}
	return days, days >= maxAgeDays
}
