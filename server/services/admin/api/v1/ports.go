package v1

import (
	"context"

	"project.com/services/admin/model"
)

type AuthService interface {
	Login(context.Context, string, string, string, model.RequestMeta) (model.LoginResult, error)
	LoginTotp(context.Context, string, string, model.RequestMeta) (model.LoginResult, error)
	Logout(context.Context, model.Principal, model.RequestMeta) error
	GetMySecurity(context.Context, int) (model.AdminSecurityStatus, error)
	ChangeMyPassword(context.Context, int, string, string) error
	SetupMyTOTP(context.Context, int) (model.TOTPSetupView, error)
	EnableMyTOTP(context.Context, int, string) error
	DisableMyTOTP(context.Context, int, string, string) error
}

type AdminService interface {
	List(context.Context, string, *int, model.Page) ([]model.Admin, int, error)
	Get(context.Context, int) (*model.Admin, error)
	Create(context.Context, model.AdminInput) (*model.Admin, error)
	Update(context.Context, int, model.AdminInput) (*model.Admin, error)
	Delete(context.Context, int) error
	ResetPassword(context.Context, int, string) error
	ResetTOTP(context.Context, int) error
	Unlock(context.Context, int) error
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
	List(context.Context, *int, model.Page, model.Principal) ([]model.Product, int, error)
	ListOptions(context.Context, model.Principal) ([]model.ProductOption, error)
	Get(context.Context, int, model.Principal) (model.Product, error)
	Create(context.Context, model.ProductCreateInput, model.Principal, model.RequestMeta) (model.Product, error)
	Update(context.Context, int, model.ProductUpdateInput, model.Principal) (model.Product, error)
	Provision(context.Context, int, model.Principal, model.RequestMeta) (model.Product, error)
}

// MaintenanceNoticeService 定义管理端单产品维护通知业务用例窄接口。
type MaintenanceNoticeService interface {
	List(context.Context, *int, *int, model.Page, model.Principal) ([]model.MaintenanceNotice, int, error)
	Create(context.Context, model.MaintenanceNoticeCreateInput, model.Principal) (model.MaintenanceNotice, error)
	Update(context.Context, int, model.MaintenanceNoticeUpdateInput, model.Principal) (model.MaintenanceNotice, error)
	Delete(context.Context, int, model.Principal) error
}

// ProductUserService 定义管理端按产品 ID 查询、创建、编辑、注销用户及查看日志与会话的窄接口。
type ProductUserService interface {
	List(context.Context, int, model.ProductUserListFilter, model.Page) ([]model.ProductUser, int, error)
	Get(context.Context, int, int) (model.ProductUser, error)
	Create(context.Context, int, model.ProductUserCreateInput, model.ProductUserActor) (model.ProductUser, error)
	Update(context.Context, int, int, model.ProductUserUpdateInput, model.ProductUserActor) (model.ProductUser, error)
	ResetPassword(context.Context, int, int, string, model.ProductUserActor) error
	Cancel(context.Context, int, int, string, model.ProductUserActor) (model.ProductUser, error)
	ListOperationLogs(context.Context, int, int, int, int) (model.ProductUserOperationLogPage, error)
	ListSessions(context.Context, int, int, bool, model.Page) ([]model.ProductUserSession, int, error)
	RevokeSessions(context.Context, int, int, string, model.ProductUserActor) error
}

// ProductSettingService 定义管理端按产品 ID 查询与修改产品认证开关设置的窄接口。
type ProductSettingService interface {
	GetAuth(context.Context, int) (model.ProductAuthSetting, error)
	UpdateAuth(context.Context, int, model.ProductAuthSetting, int) (model.ProductAuthSetting, error)
}

// SourceService 定义管理端按产品 ID 管理推广渠道、查询日汇总与设备事件日志的窄接口。
type SourceService interface {
	ListSources(context.Context, int, string, model.Page) ([]model.Source, int, error)
	CreateSource(context.Context, int, string) (model.Source, error)
	DeleteSource(context.Context, int, int) error
	ListDailyStats(context.Context, int, model.SourceDailyStatFilter) ([]model.SourceDailyStat, error)
	ListEventLogs(context.Context, int, model.SourceEventLogFilter) (model.SourceEventLogCursorPage, error)
}

// PlanService 定义管理端按产品 ID 与套餐类型管理会员套餐和积分套餐（含软删除）的窄接口。
type PlanService interface {
	ListByType(context.Context, int, int, model.PlanListFilter, model.Page) ([]model.Plan, int, error)
	GetByIDAndType(context.Context, int, int, int) (model.Plan, error)
	Create(context.Context, int, model.PlanCreateInput) (model.Plan, error)
	Update(context.Context, int, int, int, model.PlanUpdateInput) (model.Plan, error)
	Delete(context.Context, int, int, int) error
}

// SMSService 定义管理端按产品 ID 查询短信发送流水及读写产品级短信覆盖配置的窄接口。
type SMSService interface {
	ListLogs(context.Context, int, model.SMSSendLogFilter, model.Page) ([]model.SMSSendLog, int, error)
	GetSetting(context.Context, int) (model.ProductSMSSettingDetail, error)
	UpdateSetting(context.Context, int, model.ProductSMSSetting, int) (model.ProductSMSSettingDetail, error)
}

// DashboardService 定义管理端平台全局与单产品经营数据大盘查询窄接口。
type DashboardService interface {
	GetPlatform(context.Context, string, string, model.Principal) (model.PlatformDashboard, error)
	GetProduct(context.Context, int, string, string) (model.ProductDashboard, error)
}
