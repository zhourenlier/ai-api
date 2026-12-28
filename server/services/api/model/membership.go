package model

import "time"

// ClientMembershipSummary 表示面向 C 端返回的用户实时会员摘要（同步附带于 /api/v1/users/me 与 /api/v1/users/me/membership）。
type ClientMembershipSummary struct {
	IsMember        bool       `json:"isMember"`
	Status          int        `json:"status"`
	Version         int        `json:"version"`
	Level           int        `json:"level"`
	StartedAt       *time.Time `json:"startedAt,omitempty"`
	VersionExpireAt *time.Time `json:"versionExpireAt,omitempty"`
	ExpireAt        *time.Time `json:"expireAt,omitempty"`
}

// ClientMembershipGrant 表示面向 C 端展示的单条个人会员版本授权记录。
type ClientMembershipGrant struct {
	ID            int        `json:"id"`
	SourceType    int        `json:"sourceType"`
	OrderNo       string     `json:"orderNo"`
	PlanID        int        `json:"planId"`
	Version       int        `json:"version"`
	IsLifetime    bool       `json:"isLifetime"`
	DurationUnit  string     `json:"durationUnit"`
	DurationValue int        `json:"durationValue"`
	StartAt       time.Time  `json:"startAt"`
	EndAt         *time.Time `json:"endAt,omitempty"`
	Status        int        `json:"status"`
	RevokedAt     *time.Time `json:"revokedAt,omitempty"`
	CreatedAt     time.Time  `json:"createdAt"`
}
