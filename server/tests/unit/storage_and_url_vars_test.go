package unit_test

import (
	"context"
	"log/slog"
	"strings"
	"testing"
	"time"

	"project.com/conf"
	sharedmodel "project.com/model"
	"project.com/pkg/oauthx"
	"project.com/pkg/storage"
)

func TestValidateAvatarKeyRules(t *testing.T) {
	if cleaned, msg := sharedmodel.ValidateAvatarKey(""); msg != "" || cleaned != "" {
		t.Fatalf("expected empty avatar key to pass, got cleaned=%q msg=%q", cleaned, msg)
	}
	if cleaned, msg := sharedmodel.ValidateAvatarKey("avatars/test/29/20261224_a1b2c3d4.png"); msg != "" || cleaned != "avatars/test/29/20261224_a1b2c3d4.png" {
		t.Fatalf("expected valid avatar key to pass, got cleaned=%q msg=%q", cleaned, msg)
	}
	for _, invalid := range []string{
		"https://cdn.example.com/a.png",
		"http://example.com/a.png",
		"/avatars/test/a.png",
		"avatars/../secret.png",
		"avatars//double.png",
	} {
		if _, msg := sharedmodel.ValidateAvatarKey(invalid); msg == "" {
			t.Fatalf("expected invalid avatar key %q to be rejected", invalid)
		}
	}
}

func TestURLVarsResolutionAndValidation(t *testing.T) {
	urlVars := map[string]string{
		"web_url": "https://app.example.com/",
		"h5_url":  "https://m.example.com",
	}
	resolved, err := conf.ResolveURLTemplate("{web_url}/oauth/{product_key}/callback", urlVars, map[string]string{
		"product_key": "bibi",
	})
	if err != nil {
		t.Fatalf("expected valid url template resolution, got %v", err)
	}
	if resolved != "https://app.example.com/oauth/bibi/callback" {
		t.Fatalf("unexpected resolved url: %q", resolved)
	}

	if _, err := conf.ResolveURLTemplate("{missing_var}/oauth/callback", urlVars, nil); err == nil {
		t.Fatalf("expected error for missing url variable")
	}

	if err := conf.ValidateURLTemplateSyntax("{web_url}/oauth/{product_key}/callback"); err != nil {
		t.Fatalf("expected variable template syntax to be valid, got %v", err)
	}
	if err := conf.ValidateURLTemplateSyntax("not-a-valid-url"); err == nil {
		t.Fatalf("expected invalid url template syntax to fail")
	}

	// 验证 oauthx.Registry.BuildCredentials 自动替换 url_vars 与 {product_key}
	reg, err := oauthx.NewRegistry(&conf.Configs{
		JwtAuth: conf.JwtAuth{Key: "test-oauth-registry-secret-key-32bytes"},
		URLVars: map[string]string{"web_url": "https://auth.bibi.test"},
	})
	if err != nil {
		t.Fatalf("NewRegistry failed: %v", err)
	}
	secretCipher, err := reg.Cipher().Encrypt("mock-secret")
	if err != nil {
		t.Fatalf("encrypt failed: %v", err)
	}
	creds, err := reg.BuildCredentials(
		sharedmodel.OAuthProviderWeChat,
		sharedmodel.OAuthAppTypeWeb,
		"wx123",
		sharedmodel.OAuthAppConfig{
			SecretCipher: secretCipher,
			RedirectURI:  "{web_url}/oauth/{product_key}/callback",
		},
		"demo",
	)
	if err != nil {
		t.Fatalf("BuildCredentials failed: %v", err)
	}
	if creds.RedirectURI != "https://auth.bibi.test/oauth/demo/callback" {
		t.Fatalf("unexpected resolved redirect uri: %q", creds.RedirectURI)
	}
}

func TestMultiCloudStorageFactoryAndUploadSign(t *testing.T) {
	// 1. 未启用存储时安全降级为 NoopStorage，但独立 CDN 域名仍可正常返回
	cfg := &conf.Configs{
		Storage: conf.Storage{
			Enabled:       false,
			Provider:      conf.StorageProviderAliyun,
			CDNProvider:   conf.StorageProviderAliyun,
			KeyPrefix:     "dev",
			SignExpire:    10 * time.Minute,
			MaxUploadSize: 5 * 1024 * 1024,
		},
		Aliyun: conf.Aliyun{
			CDN: conf.CloudCDN{Domain: "https://cdn.example.com/"},
		},
	}
	store := storage.NewFromConfig(cfg, slog.Default())
	if store.Enabled() {
		t.Fatalf("expected noop storage when disabled")
	}
	if got := store.PublicURL("avatars/test/1/a.png"); got != "https://cdn.example.com/avatars/test/1/a.png" {
		t.Fatalf("unexpected public url: %q", got)
	}

	// 2. 启用阿里云 OSS 时签发真实结构的预签名 PUT URL（本地计算签名，无网络调用）
	cfg.Storage.Enabled = true
	cfg.Aliyun.AccessKeyID = "test-ak-id"
	cfg.Aliyun.AccessKeySecret = "test-ak-secret"
	cfg.Aliyun.OSS = conf.AliyunOSS{
		Region: "cn-hangzhou",
		Bucket: "demo-bucket",
	}
	aliyunStore := storage.NewFromConfig(cfg, slog.Default())
	if !aliyunStore.Enabled() || aliyunStore.Provider() != conf.StorageProviderAliyun {
		t.Fatalf("expected enabled aliyun storage, got enabled=%v provider=%q", aliyunStore.Enabled(), aliyunStore.Provider())
	}

	objectKey := storage.BuildObjectKey(aliyunStore.KeyPrefix(), "avatars", "test", 29, "png")
	if !strings.HasPrefix(objectKey, "dev/avatars/test/29/") || !strings.HasSuffix(objectKey, ".png") {
		t.Fatalf("unexpected generated object key: %q", objectKey)
	}
	res, err := aliyunStore.PresignPut(context.Background(), storage.PresignPutInput{
		ObjectKey:   objectKey,
		ContentType: "image/png",
		Expire:      5 * time.Minute,
	})
	if err != nil {
		t.Fatalf("PresignPut failed: %v", err)
	}
	if res.Method != "PUT" || res.ObjectKey != objectKey || !strings.Contains(res.UploadURL, "demo-bucket") || res.CDNBaseURL != "https://cdn.example.com" {
		t.Fatalf("unexpected presign result: %+v", res)
	}

	// 3. 预留字节火山引擎 TOS 驱动安全降级且独立 CDN 域名仍生效
	volcCfg := &conf.Configs{
		Storage: conf.Storage{
			Enabled:     true,
			Provider:    conf.StorageProviderVolcengine,
			CDNProvider: conf.StorageProviderVolcengine,
		},
		Volcengine: conf.Volcengine{
			CDN: conf.CloudCDN{Domain: "https://volc-cdn.example.com"},
		},
	}
	volcStore := storage.NewFromConfig(volcCfg, slog.Default())
	if volcStore.Enabled() || volcStore.CDNBaseURL() != "https://volc-cdn.example.com" {
		t.Fatalf("expected reserved volcengine noop fallback with cdn, got enabled=%v cdn=%q", volcStore.Enabled(), volcStore.CDNBaseURL())
	}
}
