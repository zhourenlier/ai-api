// Package auth 负责管理员 Bearer JWT 的签发、算法白名单校验与声明解析。
package auth

import (
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"project.com/conf"
)

// Verifier 封装基于 HS256 的管理员 JWT 签发与验签器。
type Verifier struct{ config conf.JwtAuth }

// AdminClaims 定义管理员访问令牌中携带的会话标识与令牌版本声明。
type AdminClaims struct {
	SessionID    string `json:"sid"`
	TokenVersion int    `json:"tv"`
	jwt.RegisteredClaims
}

// UserClaims 定义客户端用户访问令牌中携带的用户主键、所属产品 ID 与绑定设备码声明。
type UserClaims struct {
	UserID     int    `json:"uid"`
	ProductID  int    `json:"pid"`
	DeviceCode string `json:"dc"`
	jwt.RegisteredClaims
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

// IssueUser 为客户端用户签发带用户 ID、产品 ID 与设备码声明的 HS256 JWT。
func (verifier *Verifier) IssueUser(userID, productID int, deviceCode string) (string, error) {
	if verifier.config.Key == "" || verifier.config.Key == "replace-in-deployment" {
		return "", fmt.Errorf("jwt_auth.key must be configured for user login")
	}
	now := time.Now()
	expire := verifier.config.ExpireTimeout
	if expire <= 0 {
		expire = 24 * time.Hour
	}
	claims := UserClaims{
		UserID:     userID,
		ProductID:  productID,
		DeviceCode: deviceCode,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    "api",
			Subject:   fmt.Sprintf("%d", userID),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(expire)),
		},
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(verifier.config.Key))
}

// ParseUser 校验客户端用户 JWT 签名算法、签发方与有效期，返回包含设备码的声明对象。
func (verifier *Verifier) ParseUser(tokenString string) (*UserClaims, error) {
	claims := &UserClaims{}
	token, err := jwt.ParseWithClaims(tokenString, claims, func(token *jwt.Token) (any, error) {
		if token.Method.Alg() != jwt.SigningMethodHS256.Alg() {
			return nil, fmt.Errorf("unexpected jwt signing method")
		}
		return []byte(verifier.config.Key), nil
	}, jwt.WithIssuer("api"), jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}))
	if err != nil || !token.Valid {
		return nil, fmt.Errorf("invalid user token")
	}
	return claims, nil
}
