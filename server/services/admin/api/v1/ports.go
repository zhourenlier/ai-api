package v1

import (
	"context"

	"project.com/services/admin/model"
)

type AuthService interface {
	Login(context.Context, string, string, model.RequestMeta) (string, model.Principal, error)
	Logout(context.Context, model.Principal, model.RequestMeta) error
}

type AdminService interface {
	List(context.Context, string, string, model.Page) ([]model.Admin, int, error)
	Get(context.Context, int) (*model.Admin, error)
	Create(context.Context, model.AdminInput) (*model.Admin, error)
	Update(context.Context, int, model.AdminInput) (*model.Admin, error)
	Delete(context.Context, int) error
	ResetPassword(context.Context, int, string) error
}

type AdminGroupService interface {
	List(context.Context) ([]model.Group, error)
	Create(context.Context, model.GroupInput) (*model.Group, error)
	Update(context.Context, int, model.GroupInput) (*model.Group, error)
	Delete(context.Context, int) error
}

type PermissionService interface {
	List(context.Context) ([]model.Permission, error)
}

type AuditLogService interface {
	ListOperations(context.Context, string, string, model.Page) ([]model.OperationLog, int, error)
	GetOperation(context.Context, int) (*model.OperationLog, error)
	ListLogins(context.Context, string, string, model.Page) ([]model.LoginLog, int, error)
}
