package unit

import (
	"context"
	"net/url"
	"strings"
	"testing"

	"project.com/conf"
	sharedmodel "project.com/model"
	"project.com/pkg/oauthx"
)

func TestOAuthSecretCipherRoundTripAndMask(t *testing.T) {
	cipher, err := oauthx.NewSecretCipher("unit-test-master-secret-key-at-least-32-bytes")
	if err != nil {
		t.Fatalf("NewSecretCipher error: %v", err)
	}
	raw := "wx_secret_9876543210abcd"
	encrypted, err := cipher.Encrypt(raw)
	if err != nil {
		t.Fatalf("Encrypt error: %v", err)
	}
	if encrypted == raw || strings.Contains(encrypted, raw) {
		t.Fatalf("expected encrypted ciphertext not to contain plaintext")
	}
	decrypted, err := cipher.Decrypt(encrypted)
	if err != nil {
		t.Fatalf("Decrypt error: %v", err)
	}
	if decrypted != raw {
		t.Fatalf("expected %q, got %q", raw, decrypted)
	}
	if mask := oauthx.MaskSecret(raw); mask != "****abcd" {
		t.Fatalf("expected ****abcd, got %q", mask)
	}
	if mask := oauthx.MaskSecret("short"); mask != "****" {
		t.Fatalf("expected **** for short secret, got %q", mask)
	}
}

func TestOAuthRegistryBuildAuthURLsAcrossPlatforms(t *testing.T) {
	cfg := &conf.Configs{
		JwtAuth: conf.JwtAuth{Key: "jwt-fallback-key-for-oauth-unit-test"},
	}
	reg, err := oauthx.NewRegistry(cfg)
	if err != nil {
		t.Fatalf("NewRegistry error: %v", err)
	}
	secretCipher, err := reg.Cipher().Encrypt("test-app-secret-123456")
	if err != nil {
		t.Fatalf("Encrypt secret error: %v", err)
	}

	cases := []struct {
		name        string
		provider    int
		appType     int
		scope       string
		wantHost    string
		wantContain []string
	}{
		{
			name:        "wechat web qrconnect",
			provider:    sharedmodel.OAuthProviderWeChat,
			appType:     sharedmodel.OAuthAppTypeWeb,
			wantHost:    "open.weixin.qq.com",
			wantContain: []string{"/connect/qrconnect", "scope=snsapi_login", "project_a"},
		},
		{
			name:        "wechat mp h5 userinfo",
			provider:    sharedmodel.OAuthProviderWeChat,
			appType:     sharedmodel.OAuthAppTypeMP,
			scope:       sharedmodel.OAuthWeChatMPScopeUserInfo,
			wantHost:    "open.weixin.qq.com",
			wantContain: []string{"/connect/oauth2/authorize", "scope=snsapi_userinfo", "project_a"},
		},
		{
			name:        "wechat mp h5 base silent",
			provider:    sharedmodel.OAuthProviderWeChat,
			appType:     sharedmodel.OAuthAppTypeMP,
			scope:       sharedmodel.OAuthWeChatMPScopeBase,
			wantHost:    "open.weixin.qq.com",
			wantContain: []string{"/connect/oauth2/authorize", "scope=snsapi_base"},
		},
		{
			name:        "qq web",
			provider:    sharedmodel.OAuthProviderQQ,
			appType:     sharedmodel.OAuthAppTypeWeb,
			wantHost:    "graph.qq.com",
			wantContain: []string{"/oauth2.0/authorize", "state=state-123"},
		},
		{
			name:        "douyin web",
			provider:    sharedmodel.OAuthProviderDouyin,
			appType:     sharedmodel.OAuthAppTypeWeb,
			wantHost:    "open.douyin.com",
			wantContain: []string{"client_key=app_demo", "scope=user_info"},
		},
		{
			name:        "kuaishou web pc",
			provider:    sharedmodel.OAuthProviderKuaishou,
			appType:     sharedmodel.OAuthAppTypeWeb,
			wantHost:    "open.kuaishou.com",
			wantContain: []string{"ua=pc", "app_id=app_demo"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			creds, err := reg.BuildCredentials(
				tc.provider,
				tc.appType,
				"app_demo",
				sharedmodel.OAuthAppConfig{
					SecretCipher: secretCipher,
					SecretMasked: "****3456",
					RedirectURI:  "https://example.com/oauth/{product_key}/callback",
				},
				"project_a",
			)
			if err != nil {
				t.Fatalf("BuildCredentials error: %v", err)
			}
			provider, err := reg.Provider(tc.provider)
			if err != nil {
				t.Fatalf("Provider error: %v", err)
			}
			rawURL, err := provider.BuildAuthURL(context.Background(), oauthx.AuthURLRequest{
				Credentials: creds,
				State:       "state-123",
				Scope:       tc.scope,
			})
			if err != nil {
				t.Fatalf("BuildAuthURL error: %v", err)
			}
			parsed, err := url.Parse(rawURL)
			if err != nil {
				t.Fatalf("invalid url %q: %v", rawURL, err)
			}
			if parsed.Host != tc.wantHost {
				t.Fatalf("expected host %q, got %q (url=%s)", tc.wantHost, parsed.Host, rawURL)
			}
			for _, token := range tc.wantContain {
				if !strings.Contains(rawURL, token) {
					t.Fatalf("expected url %q to contain %q", rawURL, token)
				}
			}
		})
	}
}

func TestOAuthModelEnumsAndRegisterWayMapping(t *testing.T) {
	if !sharedmodel.IsSupportedOAuthAppType(sharedmodel.OAuthProviderWeChat, sharedmodel.OAuthAppTypeMP) {
		t.Fatalf("expected wechat mp to be supported")
	}
	if !sharedmodel.IsSupportedOAuthAppType(sharedmodel.OAuthProviderWeChat, sharedmodel.OAuthAppTypeMiniApp) {
		t.Fatalf("expected wechat miniapp to be supported")
	}
	if sharedmodel.IsSupportedOAuthAppType(sharedmodel.OAuthProviderKuaishou, sharedmodel.OAuthAppTypeMiniApp) {
		t.Fatalf("expected kuaishou miniapp to be reserved (not yet enabled)")
	}
	if got := sharedmodel.OAuthRegisterWay(sharedmodel.OAuthProviderWeChat, sharedmodel.OAuthAppTypeMiniApp); got != sharedmodel.UserRegisterWayWeChatMini {
		t.Fatalf("expected UserRegisterWayWeChatMini, got %d", got)
	}
	if got := sharedmodel.OAuthRegisterWay(sharedmodel.OAuthProviderWeChat, sharedmodel.OAuthAppTypeMP); got != sharedmodel.UserRegisterWayWeChatMP {
		t.Fatalf("expected UserRegisterWayWeChatMP, got %d", got)
	}
	if got := sharedmodel.OAuthRegisterWay(sharedmodel.OAuthProviderDouyin, sharedmodel.OAuthAppTypeWeb); got != sharedmodel.UserRegisterWayDouyin {
		t.Fatalf("expected UserRegisterWayDouyin, got %d", got)
	}
	if got := sharedmodel.OAuthRegisterWay(sharedmodel.OAuthProviderKuaishou, sharedmodel.OAuthAppTypeWeb); got != sharedmodel.UserRegisterWayKuaishou {
		t.Fatalf("expected UserRegisterWayKuaishou, got %d", got)
	}
}
