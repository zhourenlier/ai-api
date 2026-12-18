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
	List(context.Context, string, *int, model.Page) ([]model.Admin, int, error)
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

// ProductService 定义管理端产品管理业务用例窄接口。
type ProductService interface {
	List(context.Context, *int, model.Page) ([]model.Product, int, error)
	ListOptions(context.Context) ([]model.ProductOption, error)
	Get(context.Context, int) (model.Product, error)
	Create(context.Context, model.ProductCreateInput, model.Principal, model.RequestMeta) (model.Product, error)
	Update(context.Context, int, model.ProductUpdateInput) (model.Product, error)
	Provision(context.Context, int, model.Principal, model.RequestMeta) (model.Product, error)
}

// MaintenanceNoticeService 定义管理端单产品维护通知业务用例窄接口。
type MaintenanceNoticeService interface {
	List(context.Context, *int, *int, model.Page) ([]model.MaintenanceNotice, int, error)
	Create(context.Context, model.MaintenanceNoticeCreateInput, model.Principal) (model.MaintenanceNotice, error)
	Update(context.Context, int, model.MaintenanceNoticeUpdateInput, model.Principal) (model.MaintenanceNotice, error)
	Delete(context.Context, int) error
}

// ProductUserService 定义管理端按产品 ID 查询与管理产品用户的窄接口。
type ProductUserService interface {
	List(context.Context, int, string, *int, model.Page) ([]model.ProductUser, int, error)
	Get(context.Context, int, int) (model.ProductUser, error)
	Update(context.Context, int, int, model.ProductUserUpdateInput) (model.ProductUser, error)
}

// SourceService 定义管理端按产品 ID 管理推广渠道、查询日汇总与设备事件日志的窄接口。
type SourceService interface {
	ListSources(context.Context, int, string, model.Page) ([]model.Source, int, error)
	CreateSource(context.Context, int, string) (model.Source, error)
	DeleteSource(context.Context, int, int) error
	ListDailyStats(context.Context, int, model.SourceDailyStatFilter) ([]model.SourceDailyStat, error)
	ListEventLogs(context.Context, int, model.SourceEventLogFilter) (model.SourceEventLogCursorPage, error)
}
