package model

import "time"

// UserMembership 表示管理端查看的单个用户实时会员状态领域对象。
type UserMembership struct {
	UserID          int
	IsMember        bool
	Status          int
	Version         int
	Level           int
	StartedAt       *time.Time
	VersionExpireAt *time.Time
	ExpireAt        *time.Time
	UpdatedAt       *time.Time
}

// MembershipGrant 表示管理端查看的单条会员套餐版本授权记录。
type MembershipGrant struct {
	ID              int
	UserID          int
	SourceType      int
	OrderNo         string
	PlanID          int
	OperatorAdminID int
	Version         int
	IsLifetime      bool
	DurationUnit    string
	DurationValue   int
	GrantedSeconds  int64
	StartAt         time.Time
	EndAt           *time.Time
	Status          int
	RevokedAt       *time.Time
	Remark          string
	CreatedAt       time.Time
}

// MembershipGrantCreateInput 描述后台管理员手动给用户授权会员版本的业务入参。
type MembershipGrantCreateInput struct {
	UserID          int
	Version         int
	DurationUnit    string
	DurationValue   int
	OperatorAdminID int
	Remark          string
}

// MembershipGrantListFilter 描述后台分页查询会员授权记录的过滤条件。
type MembershipGrantListFilter struct {
	UserID     *int
	SourceType *int
	Status     *int
	OrderNo    string
}
