package unit_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"project.com/conf"
	"project.com/pkg/redisx"
	"project.com/pkg/totp"
)

func TestTOTPGenerateVerifyAndEncryptRoundTrip(t *testing.T) {
	secret, err := totp.GenerateSecret()
	if err != nil {
		t.Fatalf("GenerateSecret failed: %v", err)
	}
	if len(secret) < 16 {
		t.Fatalf("expected base32 secret length >= 16, got %d", len(secret))
	}

	uri := totp.BuildOTPAuthURI("ProjectAdmin", "root", secret)
	if !strings.HasPrefix(uri, "otpauth://totp/") || !strings.Contains(uri, "secret="+secret) {
		t.Fatalf("unexpected otpauth uri: %s", uri)
	}

	now := time.Unix(1700000000, 0).UTC()
	code, err := totp.GenerateCode(secret, now)
	if err != nil {
		t.Fatalf("GenerateCode failed: %v", err)
	}
	if len(code) != 6 {
		t.Fatalf("expected 6-digit code, got %q", code)
	}

	if step, ok := totp.VerifyCode(secret, code, now); !ok || step <= 0 {
		t.Fatalf("VerifyCode should accept current step code")
	}
	if _, ok := totp.VerifyCode(secret, code, now.Add(30*time.Second)); !ok {
		t.Fatalf("VerifyCode should accept +1 step skew")
	}
	if _, ok := totp.VerifyCode(secret, code, now.Add(-30*time.Second)); !ok {
		t.Fatalf("VerifyCode should accept -1 step skew")
	}
	if _, ok := totp.VerifyCode(secret, code, now.Add(90*time.Second)); ok {
		t.Fatalf("VerifyCode should reject +3 step skew")
	}
	if _, ok := totp.VerifyCode(secret, "12345", now); ok {
		t.Fatalf("VerifyCode should reject non-6-digit code")
	}

	cipher := totp.NewCipher("admin-jwt-secret-key-for-test")
	enc, err := cipher.Encrypt(secret)
	if err != nil {
		t.Fatalf("Encrypt failed: %v", err)
	}
	if enc == secret || enc == "" {
		t.Fatalf("expected encrypted payload different from plaintext")
	}
	dec, err := cipher.Decrypt(enc)
	if err != nil {
		t.Fatalf("Decrypt failed: %v", err)
	}
	if dec != secret {
		t.Fatalf("expected decrypted secret %q, got %q", secret, dec)
	}
	if _, err := totp.NewCipher("wrong-key").Decrypt(enc); err == nil {
		t.Fatalf("expected Decrypt to fail with wrong key")
	}
}

func TestAdminSecurityConfigIPWhitelistAndDefaults(t *testing.T) {
	cfg := conf.AdminSecurity{}
	if !cfg.IsAdminIPAllowed("203.0.113.10") {
		t.Fatalf("empty whitelist should allow all IPs")
	}

	cfg.IPWhitelist = []string{"127.0.0.1", "10.20.0.0/16", "2001:db8::/32"}
	if !cfg.IsAdminIPAllowed("127.0.0.1") {
		t.Fatalf("exact IPv4 should be allowed")
	}
	if !cfg.IsAdminIPAllowed("10.20.55.9") {
		t.Fatalf("CIDR IPv4 should be allowed")
	}
	if !cfg.IsAdminIPAllowed("2001:db8::1") {
		t.Fatalf("CIDR IPv6 should be allowed")
	}
	if cfg.IsAdminIPAllowed("198.51.100.7") {
		t.Fatalf("non-whitelisted IPv4 should be blocked")
	}
	if cfg.IsAdminIPAllowed("invalid-ip") {
		t.Fatalf("invalid IP should be blocked when whitelist is non-empty")
	}

	rootCfg := &conf.Configs{JwtAuth: conf.JwtAuth{Key: "jwt-fallback"}}
	if got := rootCfg.EffectiveTOTPSecret(); got != "jwt-fallback" {
		t.Fatalf("expected jwt fallback secret, got %q", got)
	}
	rootCfg.OAuth.SecretKey = "oauth-fallback"
	if got := rootCfg.EffectiveTOTPSecret(); got != "oauth-fallback" {
		t.Fatalf("expected oauth fallback secret, got %q", got)
	}
	rootCfg.AdminSecurity.TOTP.SecretKey = "totp-dedicated"
	if got := rootCfg.EffectiveTOTPSecret(); got != "totp-dedicated" {
		t.Fatalf("expected dedicated totp secret, got %q", got)
	}
}

func TestAdminSecurityStoreNilRedisGracefulDegrade(t *testing.T) {
	store := redisx.NewAdminSecurityStore(nil)
	ctx := context.Background()

	if locked, ttl := store.IsLoginLocked(ctx, "root"); locked || ttl != 0 {
		t.Fatalf("nil redis IsLoginLocked expected (false,0), got (%v,%d)", locked, ttl)
	}
	if nowLocked, count := store.RecordLoginFailure(ctx, "root", 5, 15*time.Minute, 15*time.Minute); nowLocked || count != 0 {
		t.Fatalf("nil redis RecordLoginFailure expected (false,0), got (%v,%d)", nowLocked, count)
	}
	store.ClearLoginFailures(ctx, "root")
	if ok := store.MarkTOTPStepUsed(ctx, 1, 100, 90*time.Second); !ok {
		t.Fatalf("nil redis MarkTOTPStepUsed expected true (graceful degrade)")
	}
}
