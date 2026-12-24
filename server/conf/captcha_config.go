package conf

import "time"

// Captcha 描述滑动拼图验证码的启停开关、挑战有效期、一次性票据有效期与坐标容差配置。
type Captcha struct {
	Enabled      *bool         `yaml:"enabled" mapstructure:"enabled"`
	ChallengeTTL time.Duration `yaml:"challenge_ttl" mapstructure:"challenge_ttl"`
	TicketTTL    time.Duration `yaml:"ticket_ttl" mapstructure:"ticket_ttl"`
	TolerancePx  int           `yaml:"tolerance_px" mapstructure:"tolerance_px"`
}

// IsEnabled 返回是否启用发短信前的滑动拼图验证码强制核验（未显式配置时默认开启）。
func (c Captcha) IsEnabled() bool {
	return c.Enabled == nil || *c.Enabled
}

// applyCaptchaDefaults 为滑动拼图验证码配置填充安全默认值（默认开启、2 分钟有效期、±5px 容差）。
func applyCaptchaDefaults(captcha *Captcha) {
	if captcha == nil {
		return
	}
	if captcha.Enabled == nil {
		enabled := true
		captcha.Enabled = &enabled
	}
	if captcha.ChallengeTTL <= 0 {
		captcha.ChallengeTTL = 2 * time.Minute
	}
	if captcha.TicketTTL <= 0 {
		captcha.TicketTTL = 2 * time.Minute
	}
	if captcha.TolerancePx <= 0 || captcha.TolerancePx > 30 {
		captcha.TolerancePx = 5
	}
}
