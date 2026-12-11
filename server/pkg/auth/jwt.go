package auth

import (
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"project.com/conf"
)

type Verifier struct{ config conf.JwtAuth }

type AdminClaims struct {
	SessionID    string `json:"sid"`
	TokenVersion int    `json:"tv"`
	jwt.RegisteredClaims
}

func New(config *conf.Configs) *Verifier { return &Verifier{config: config.JwtAuth} }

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
