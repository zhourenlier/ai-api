package model

// PermissionCatalog 定义全后台系统唯一权限目录，由 seed/bootstrap 幂等同步至主库并自动授予 root 组。
// 后续新增或调整权限码时，仅需维护本清单后重新执行 `task seed:run`。
var PermissionCatalog = []PermissionInput{
	{Code: "system.admin.read", Name: "查看管理员", Module: "系统管理"},
	{Code: "system.admin.create", Name: "创建管理员", Module: "系统管理"},
	{Code: "system.admin.update", Name: "编辑管理员", Module: "系统管理"},
	{Code: "system.admin.delete", Name: "删除管理员", Module: "系统管理"},
	{Code: "system.admin-group.read", Name: "查看管理员组", Module: "系统管理"},
	{Code: "system.admin-group.create", Name: "创建管理员组", Module: "系统管理"},
	{Code: "system.admin-group.update", Name: "编辑管理员组", Module: "系统管理"},
	{Code: "system.admin-group.delete", Name: "删除管理员组", Module: "系统管理"},
	{Code: "system.permission.read", Name: "查看权限目录", Module: "系统管理"},
	{Code: "system.audit-log.read", Name: "查看审计日志", Module: "系统管理"},
	{Code: "system.product.read", Name: "查看产品列表", Module: "产品管理"},
	{Code: "system.product.create", Name: "创建产品", Module: "产品管理"},
	{Code: "system.product.update", Name: "编辑产品", Module: "产品管理"},
	{Code: "system.product.provision", Name: "重新建库迁移", Module: "产品管理"},
	{Code: "system.maintenance.read", Name: "查看维护通知", Module: "产品管理"},
	{Code: "system.maintenance.create", Name: "创建维护通知", Module: "产品管理"},
	{Code: "system.maintenance.update", Name: "编辑维护通知", Module: "产品管理"},
	{Code: "system.maintenance.delete", Name: "删除维护通知", Module: "产品管理"},
	{Code: "product.user.read", Name: "查看产品用户", Module: "产品业务"},
	{Code: "product.user.update", Name: "编辑产品用户", Module: "产品业务"},
	{Code: "product.source.read", Name: "查看推广渠道", Module: "推广统计"},
	{Code: "product.source.create", Name: "新增推广渠道", Module: "推广统计"},
	{Code: "product.source.delete", Name: "删除推广渠道", Module: "推广统计"},
	{Code: "product.analytics.read", Name: "查看事件统计与设备日志", Module: "推广统计"},
}
