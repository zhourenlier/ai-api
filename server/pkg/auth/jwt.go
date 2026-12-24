// Package auth 负责管理员与客户端用户 Bearer JWT 的签发、算法白名单校验、声明解析及刷新凭证生成。
package auth

import (
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"project.com/conf"
)

// ErrTokenExpired 表示 JWT 签名有效但已超过有效期，供鉴权层返回 TOKEN_EXPIRED 引导客户端刷新。
var ErrTokenExpired = errors.New("token expired")

// Verifier 封装基于 HS256 的管理员与用户端 JWT 签发与验签器。
type Verifier struct{ config conf.JwtAuth }

// AdminClaims 定义管理员访问令牌中携带的会话标识与令牌版本声明。
type AdminClaims struct {
	SessionID    string `json:"sid"`
	TokenVersion int    `json:"tv"`
	jwt.RegisteredClaims
}

// UserClaims 定义客户端用户访问令牌中携带的用户主键、所属产品 ID、会话 ID、令牌代号与绑定设备码声明。
type UserClaims struct {
	UserID     int    `json:"uid"`
	ProductID  int    `json:"pid"`
	SessionID  string `json:"sid"`
	TokenGen   int    `json:"gen"`
	DeviceCode string `json:"dc"`
	jwt.RegisteredClaims
}

// UserTokenInput 封装签发客户端用户 Access JWT 所需的全部参数。
type UserTokenInput struct {
	UserID     int
	ProductID  int
	SessionID  string
	TokenGen   int
	DeviceCode string
	TTL        time.Duration
}

// New 按配置初始化 JWT 验签器。
func New(config *conf.Configs) *Verifier { return &Verifier{config: config.JwtAuth} }

// IssueAdmin 为指定管理员签发带会话 ID 与令牌版本的 HS256 JWT，拒绝使用默认占位密钥。
func (verifier *Verifier) IssueAdmin(adminID int, sessionID string, tokenVersion int) (string, error) {
	if verifier.config.Key == "" || verifier.config.Key == "replace-in-deployment" {
		return "", fmt.Errorf("jwt_auth.key must be configured for administrator login")
	}
	now := time.Now()
	claims := AdminClaims{SessionID: sessionID, TokenVersion: tokenVersion, RegisteredClaims: jwt.RegisteredClaims{
		Issuer:    "admin",
		Subject:   fmt.Sprintf("%d", adminID),
		IssuedAt:  jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(now.Add(verifier.config.ExpireTimeout)),
	}}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(verifier.config.Key))
}

// ParseAdmin 校验管理员 JWT 签名算法、签发方与有效期，返回解析后的声明对象。
func (verifier *Verifier) ParseAdmin(tokenString string) (*AdminClaims, error) {
	claims := &AdminClaims{}
	token, err := jwt.ParseWithClaims(tokenString, claims, func(token *jwt.Token) (any, error) {
		if token.Method.Alg() != jwt.SigningMethodHS256.Alg() {
			return nil, fmt.Errorf("unexpected jwt signing method")
		}
		return []byte(verifier.config.Key), nil
	}, jwt.WithIssuer("admin"), jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}))
	if err != nil || !token.Valid {
		return nil, fmt.Errorf("invalid administrator token")
	}
	return claims, nil
}

// IssueUser 为客户端用户签发带用户 ID、产品 ID、会话 ID、令牌代号与设备码声明的 HS256 JWT，并返回过期时间。
func (verifier *Verifier) IssueUser(input UserTokenInput) (string, time.Time, error) {
	if verifier.config.Key == "" || verifier.config.Key == "replace-in-deployment" {
		return "", time.Time{}, fmt.Errorf("jwt_auth.key must be configured for user login")
	}
	now := time.Now()
	expire := input.TTL
	if expire <= 0 {
		expire = 2 * time.Hour
	}
	gen := input.TokenGen
	if gen <= 0 {
		gen = 1
	}
	expiresAt := now.Add(expire)
	claims := UserClaims{
		UserID:     input.UserID,
		ProductID:  input.ProductID,
		SessionID:  input.SessionID,
		TokenGen:   gen,
		DeviceCode: input.DeviceCode,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    "api",
			Subject:   fmt.Sprintf("%d", input.UserID),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(expiresAt),
		},
	}
	signed, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(verifier.config.Key))
	if err != nil {
		return "", time.Time{}, err
	}
	return signed, expiresAt, nil
}

// ParseUser 校验客户端用户 JWT 签名算法、签发方与有效期；过期时返回 ErrTokenExpired。
func (verifier *Verifier) ParseUser(tokenString string) (*UserClaims, error) {
	claims := &UserClaims{}
	token, err := jwt.ParseWithClaims(tokenString, claims, func(token *jwt.Token) (any, error) {
		if token.Method.Alg() != jwt.SigningMethodHS256.Alg() {
			return nil, fmt.Errorf("unexpected jwt signing method")
		}
		return []byte(verifier.config.Key), nil
	}, jwt.WithIssuer("api"), jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}))
	if err != nil {
		if errors.Is(err, jwt.ErrTokenExpired) {
			return nil, ErrTokenExpired
		}
		return nil, fmt.Errorf("invalid user token")
	}
	if !token.Valid {
		return nil, fmt.Errorf("invalid user token")
	}
	return claims, nil
}
