// Package internalauth 实现面向内部子系统的 sysKey 短时效 HS256 JWT 签发、验签、来源 IP 与禁止路由黑名单校验。
package internalauth

import (
	"errors"
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const (
	// TokenIssuer 为 sysKey 内部令牌的固定签发方标识，与普通用户（api）和管理员（admin）严格隔离。
	TokenIssuer = "internal"
	// ClientStatusEnabled 表示子系统处于启用状态。
	ClientStatusEnabled = 1
)

var (
	// ErrDisabled 表示内部鉴权总开关未开启。
	ErrDisabled = errors.New("internal auth disabled")
	// ErrTokenInvalid 表示令牌格式错误、kid 未注册、签名不匹配或声明不合法。
	ErrTokenInvalid = errors.New("internal token invalid")
	// ErrTokenExpired 表示令牌已过期、有效期超过上限或签发时间超前。
	ErrTokenExpired = errors.New("internal token expired")
	// ErrClientDisabled 表示目标子系统已被停用。
	ErrClientDisabled = errors.New("internal client disabled")
	// ErrIPForbidden 表示来源 IP 未命中该子系统白名单。
	ErrIPForbidden = errors.New("internal ip forbidden")
	// ErrProductForbidden 表示产品标识不一致或未在该子系统授权范围内。
	ErrProductForbidden = errors.New("internal product forbidden")
	// ErrRouteForbidden 表示目标路由命中内部调用禁止黑名单。
	ErrRouteForbidden = errors.New("internal route forbidden")
)

// DefaultDeniedRoutes 定义代码内置的核心禁止路由黑名单（强绑定密码校验或设备会话的接口，不可通过配置放开）。
var DefaultDeniedRoutes = []string{
	"POST /api/v1/users",
	"POST /api/v1/users/login",
	"POST /api/v1/users/token/refresh",
	"POST /api/v1/users/logout",
	"POST /api/v1/users/me/password",
	"POST /api/v1/users/me/cancel",
}

// Claims 定义 sysKey 内部令牌载荷结构（与普通用户 UserClaims 对齐，不含 sid/gen）。
type Claims struct {
	UserID     int    `json:"uid"`
	ProductKey string `json:"pk"`
	DeviceCode string `json:"dc,omitempty"`
	jwt.RegisteredClaims
}

// ClientConfig 描述单个子系统在验签器中的规则快照。
type ClientConfig struct {
	ClientID        string
	Name            string
	Status          int
	Secrets         []string
	AllowedProducts []string
	IPWhitelist     []string
	EncryptRequired bool
}

// Config 描述 sysKey 验签器的运行参数。
type Config struct {
	Enabled      bool
	MaxTTL       time.Duration
	ClockSkew    time.Duration
	DeniedRoutes []string
	Clients      []ClientConfig
}

// VerifyRequest 封装单次 sysKey 鉴权校验所需的请求上下文参数。
type VerifyRequest struct {
	Token      string
	ClientIP   string
	Method     string
	Route      string
	ProductKey string
	Now        time.Time
}

// VerifiedResult 描述 sysKey 验签与访问控制全部通过后的结果。
type VerifiedResult struct {
	ClientID        string
	UserID          int
	ProductKey      string
	DeviceCode      string
	EncryptRequired bool
}

// SignInput 封装签发 sysKey 内部令牌所需的参数。
type SignInput struct {
	ClientID   string
	Secret     string
	UserID     int
	ProductKey string
	DeviceCode string
	TTL        time.Duration
	Now        time.Time
}

// Verifier 负责执行 sysKey 令牌验签、禁止路由黑名单拦截、IP 白名单与产品范围校验。
type Verifier struct {
	enabled      bool
	maxTTL       time.Duration
	clockSkew    time.Duration
	deniedRoutes []string
	clients      map[string]ClientConfig
}

// NewVerifier 按配置构建不可变 sysKey 验签器，自动合并代码内置默认黑名单与配置追加黑名单。
func NewVerifier(cfg Config) *Verifier {
	maxTTL := cfg.MaxTTL
	if maxTTL <= 0 {
		maxTTL = 5 * time.Minute
	}
	clockSkew := cfg.ClockSkew
	if clockSkew <= 0 {
		clockSkew = 30 * time.Second
	}
	denied := make([]string, 0, len(DefaultDeniedRoutes)+len(cfg.DeniedRoutes))
	denied = append(denied, DefaultDeniedRoutes...)
	for _, rule := range cfg.DeniedRoutes {
		if trimmed := strings.TrimSpace(rule); trimmed != "" {
			denied = append(denied, trimmed)
		}
	}
	clients := make(map[string]ClientConfig, len(cfg.Clients))
	for _, client := range cfg.Clients {
		cid := strings.TrimSpace(client.ClientID)
		if cid == "" {
			continue
		}
		client.ClientID = cid
		clients[cid] = client
	}
	return &Verifier{
		enabled:      cfg.Enabled,
		maxTTL:       maxTTL,
		clockSkew:    clockSkew,
		deniedRoutes: denied,
		clients:      clients,
	}
}

// Sign 为指定子系统签发短时效 HS256 sysKey JWT（不含 "sysKey " 前缀）。
func Sign(input SignInput) (string, error) {
	cid := strings.TrimSpace(input.ClientID)
	sec := strings.TrimSpace(input.Secret)
	pk := strings.TrimSpace(input.ProductKey)
	if cid == "" || sec == "" || input.UserID <= 0 || pk == "" {
		return "", fmt.Errorf("client_id, secret, user_id and product_key are required")
	}
	now := input.Now
	if now.IsZero() {
		now = time.Now()
	}
	ttl := input.TTL
	if ttl <= 0 {
		ttl = 5 * time.Minute
	}
	claims := Claims{
		UserID:     input.UserID,
		ProductKey: pk,
		DeviceCode: strings.TrimSpace(input.DeviceCode),
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    TokenIssuer,
			Subject:   fmt.Sprintf("%d", input.UserID),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(ttl)),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	token.Header["kid"] = cid
	return token.SignedString([]byte(sec))
}

// Verify 按“禁止路由 → 子系统启停 → IP 白名单 → 签名与时效 → 产品一致性与范围”顺序校验 sysKey 请求。
func (v *Verifier) Verify(req VerifyRequest) (VerifiedResult, error) {
	if v == nil || !v.enabled {
		return VerifiedResult{}, ErrDisabled
	}
	if v.IsDeniedRoute(req.Method, req.Route) {
		return VerifiedResult{}, ErrRouteForbidden
	}
	clientID, err := extractKeyID(req.Token)
	if err != nil {
		return VerifiedResult{}, ErrTokenInvalid
	}
	client, ok := v.clients[clientID]
	if !ok {
		return VerifiedResult{}, ErrTokenInvalid
	}
	if client.Status != ClientStatusEnabled {
		return VerifiedResult{}, ErrClientDisabled
	}
	if !MatchIP(req.ClientIP, client.IPWhitelist) {
		return VerifiedResult{}, ErrIPForbidden
	}
	now := req.Now
	if now.IsZero() {
		now = time.Now()
	}
	claims, err := v.parseWithSecrets(req.Token, client.Secrets, now)
	if err != nil {
		return VerifiedResult{}, err
	}
	if claims.UserID <= 0 {
		return VerifiedResult{}, ErrTokenInvalid
	}
	reqPK := strings.TrimSpace(req.ProductKey)
	tokPK := strings.TrimSpace(claims.ProductKey)
	if tokPK == "" || (reqPK != "" && tokPK != reqPK) || !MatchProduct(tokPK, client.AllowedProducts) {
		return VerifiedResult{}, ErrProductForbidden
	}
	deviceCode := strings.TrimSpace(claims.DeviceCode)
	if deviceCode == "" {
		deviceCode = "internal:" + client.ClientID
	}
	return VerifiedResult{
		ClientID:        client.ClientID,
		UserID:          claims.UserID,
		ProductKey:      tokPK,
		DeviceCode:      deviceCode,
		EncryptRequired: client.EncryptRequired,
	}, nil
}

// IsDeniedRoute 判断给定的请求方法与路由是否命中任一禁止规则。
func (v *Verifier) IsDeniedRoute(method, route string) bool {
	if v == nil {
		return false
	}
	for _, rule := range v.deniedRoutes {
		if MatchRoutePattern(method, route, rule) {
			return true
		}
	}
	return false
}

// parseWithSecrets 依次尝试子系统的多把密钥验签并校验 iss、有效期上限与时钟偏差。
func (v *Verifier) parseWithSecrets(tokenStr string, secrets []string, now time.Time) (*Claims, error) {
	var lastErr error
	for _, secret := range secrets {
		sec := strings.TrimSpace(secret)
		if sec == "" {
			continue
		}
		claims := &Claims{}
		parsed, err := jwt.ParseWithClaims(
			tokenStr,
			claims,
			func(token *jwt.Token) (any, error) {
				if token.Method.Alg() != jwt.SigningMethodHS256.Alg() {
					return nil, ErrTokenInvalid
				}
				return []byte(sec), nil
			},
			jwt.WithIssuer(TokenIssuer),
			jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
			jwt.WithTimeFunc(func() time.Time { return now }),
			jwt.WithLeeway(v.clockSkew),
		)
		if err != nil {
			if errors.Is(err, jwt.ErrTokenExpired) {
				lastErr = ErrTokenExpired
			} else if lastErr == nil {
				lastErr = ErrTokenInvalid
			}
			continue
		}
		if parsed != nil && parsed.Valid {
			return validateTokenTiming(claims, now, v.maxTTL, v.clockSkew)
		}
	}
	if lastErr != nil {
		return nil, lastErr
	}
	return nil, ErrTokenInvalid
}

// validateTokenTiming 校验令牌必须包含 iat/exp，且有效时长不超过 maxTTL、签发时间未超前 clockSkew。
func validateTokenTiming(claims *Claims, now time.Time, maxTTL, clockSkew time.Duration) (*Claims, error) {
	if claims.IssuedAt == nil || claims.ExpiresAt == nil {
		return nil, ErrTokenInvalid
	}
	iat := claims.IssuedAt.Time
	exp := claims.ExpiresAt.Time
	if iat.After(now.Add(clockSkew)) {
		return nil, ErrTokenExpired
	}
	if !exp.After(iat) || exp.Sub(iat) > maxTTL {
		return nil, ErrTokenExpired
	}
	return claims, nil
}

// extractKeyID 在验签前仅解析 JWT Header 读取子系统标识 kid。
func extractKeyID(tokenStr string) (string, error) {
	trimmed := strings.TrimSpace(tokenStr)
	if trimmed == "" {
		return "", ErrTokenInvalid
	}
	parser := jwt.NewParser()
	token, _, err := parser.ParseUnverified(trimmed, &Claims{})
	if err != nil || token == nil {
		return "", ErrTokenInvalid
	}
	rawKid, ok := token.Header["kid"]
	if !ok {
		return "", ErrTokenInvalid
	}
	kid, ok := rawKid.(string)
	if !ok || strings.TrimSpace(kid) == "" {
		return "", ErrTokenInvalid
	}
	return strings.TrimSpace(kid), nil
}

// MatchProduct 校验目标产品标识是否命中子系统允许的产品列表（包含 "*" 时放行全部产品）。
func MatchProduct(productKey string, allowed []string) bool {
	if len(allowed) == 0 {
		return false
	}
	for _, item := range allowed {
		rule := strings.TrimSpace(item)
		if rule == "*" || rule == productKey {
			return true
		}
	}
	return false
}

// MatchIP 校验来源 IP 是否命中白名单（支持单 IP、CIDR 网段或 "*"；白名单为空表示不限制）。
func MatchIP(clientIP string, whitelist []string) bool {
	if len(whitelist) == 0 {
		return true
	}
	ip := net.ParseIP(strings.TrimSpace(clientIP))
	for _, raw := range whitelist {
		rule := strings.TrimSpace(raw)
		if rule == "" || rule == "*" {
			return true
		}
		if strings.Contains(rule, "/") {
			if ip == nil {
				continue
			}
			_, network, err := net.ParseCIDR(rule)
			if err == nil && network.Contains(ip) {
				return true
			}
			continue
		}
		if rule == strings.TrimSpace(clientIP) {
			return true
		}
		if ip != nil {
			if parsed := net.ParseIP(rule); parsed != nil && parsed.Equal(ip) {
				return true
			}
		}
	}
	return false
}

// MatchRoutePattern 判断请求方法与路由路径是否命中规则（格式如 "POST /api/v1/users/login"、"* /api/v1/users/*"）。
func MatchRoutePattern(method, route, pattern string) bool {
	parts := strings.Fields(strings.TrimSpace(pattern))
	if len(parts) == 0 {
		return false
	}
	ruleMethod := "*"
	rulePath := parts[0]
	if len(parts) >= 2 {
		ruleMethod = strings.ToUpper(parts[0])
		rulePath = parts[1]
	}
	if ruleMethod != "*" && !strings.EqualFold(ruleMethod, strings.TrimSpace(method)) {
		return false
	}
	target := strings.TrimSpace(route)
	if rulePath == "*" {
		return true
	}
	if strings.HasSuffix(rulePath, "/*") {
		prefix := strings.TrimSuffix(rulePath, "*")
		return strings.HasPrefix(target, prefix) || target == strings.TrimSuffix(prefix, "/")
	}
	return target == rulePath
}
