package model

import "time"

// LoginResult 表示管理员登录结果：若账号开启 2FA 且未传动态码则返回临时 challengeToken 进入第二步。
type LoginResult struct {
	AccessToken    string
	Admin          Principal
	RequiresTOTP   bool
	ChallengeToken string
}

// TOTPSetupView 描述管理员扫码绑定谷歌验证器所需的临时密钥与 otpauth URI。
type TOTPSetupView struct {
	Secret     string
	OTPAuthURI string
	Issuer     string
}

// AdminSecurityStatus 描述当前已登录管理员的安全中心摘要状态。
type AdminSecurityStatus struct {
	TOTPEnabled        bool
	PasswordChangedAt  *time.Time
	PasswordAgeDays    int
	PasswordMaxAgeDays int
	PasswordExpired    bool
	IPWhitelistEnabled bool
}
