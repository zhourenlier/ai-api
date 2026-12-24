package model

// ProductTarget 描述请求上下文中已解析的目标产品信息，内部一律使用整数 ID 路由连接池。
type ProductTarget struct {
	ID        int
	Key       string
	QueueMode string
}

// AuthConfig 表示返回给客户端的当前产品注册、登录开关及已启用的第三方登录平台清单。
type AuthConfig struct {
	PasswordRegisterEnabled bool
	PasswordLoginEnabled    bool
	WebOAuthProviders       []string
	MPOAuthProviders        []string
	MiniAppOAuthProviders   []string
}
