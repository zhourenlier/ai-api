package keys

import "fmt"

// OAuthState 构造网页扫码或公众号 H5 授权一次性 state 票据的 Redis 键。
func OAuthState(state string) string {
	return fmt.Sprintf("oauth:state:%s", state)
}

// ProductOAuthConfig 构造指定产品第三方登录启用配置缓存的 Redis 键。
func ProductOAuthConfig(productID int) string {
	return fmt.Sprintf("oauth:product_cfg:%d", productID)
}

// OAuthMiniSession 构造微信小程序 session_key 密文短期缓存的 Redis 键。
func OAuthMiniSession(productID, userID, oauthAppID int) string {
	return fmt.Sprintf("oauth:wx_session:%d:%d:%d", productID, userID, oauthAppID)
}
