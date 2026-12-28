// Package api 负责按 OpenAPI 契约组织管理端路由分组与中间件挂载顺序。
package api

import (
	"github.com/gin-gonic/gin"
	"project.com/pkg/httpmw"
	"project.com/pkg/httpx"
	v1 "project.com/services/admin/api/v1"
)

// RouteMiddlewares 聚合管理端路由所需的认证、授权、审计与产品上下文解析中间件。
type RouteMiddlewares struct {
	Authenticate   gin.HandlerFunc
	Authorize      func(string) gin.HandlerFunc
	Audit          func(string, string, string) gin.HandlerFunc
	ResolveProduct gin.HandlerFunc
}

// RegisterRoutes 按 OpenAPI 注册管理端路由，严格分离认证、产品上下文解析与权限授权中间件。
func RegisterRoutes(
	router *gin.Engine,
	health *httpmw.Health,
	servers *v1.Servers,
	middlewares RouteMiddlewares,
) {
	authenticate := middlewares.Authenticate
	authorize := middlewares.Authorize
	audit := middlewares.Audit
	resolveProduct := middlewares.ResolveProduct
	healthHandler := func(ctx *gin.Context) {
		httpx.Success(ctx, struct {
			Service string `json:"service"`
		}{Service: health.Service()}, "service is healthy")
	}
	router.GET("/health", healthHandler)
	router.GET("/admin/v1/health", healthHandler)

	base := router.Group("/admin/v1")
	base.POST("/auth/login", servers.Auth.Login)

	authenticated := base.Group("")
	authenticated.Use(authenticate)
	authenticated.POST("/auth/logout", servers.Auth.Logout)
	authenticated.GET("/auth/me", servers.Auth.Me)
	authenticated.POST("/batch/query", v1.NewBatchQueryHandler(router))
	authenticated.GET("/permissions", authorize("system.permission.read"), servers.Permission.List)
	authenticated.GET("/admins", authorize("system.admin.read"), servers.Admin.List)
	authenticated.POST("/admins", audit("system.admin.create", "admin.create", "admin"), authorize("system.admin.create"), servers.Admin.Create)
	authenticated.GET("/admins/:id", authorize("system.admin.read"), servers.Admin.Get)
	authenticated.PATCH("/admins/:id", audit("system.admin.update", "admin.update", "admin"), authorize("system.admin.update"), servers.Admin.Update)
	authenticated.DELETE("/admins/:id", audit("system.admin.delete", "admin.delete", "admin"), authorize("system.admin.delete"), servers.Admin.Delete)
	authenticated.POST("/admins/:id/reset-password", audit("system.admin.update", "admin.reset-password", "admin"), authorize("system.admin.update"), servers.Admin.ResetPassword)
	authenticated.GET("/admin-groups", authorize("system.admin-group.read"), servers.AdminGroup.List)
	authenticated.POST("/admin-groups", audit("system.admin-group.create", "admin-group.create", "admin_group"), authorize("system.admin-group.create"), servers.AdminGroup.Create)
	authenticated.PATCH("/admin-groups/:id", audit("system.admin-group.update", "admin-group.update", "admin_group"), authorize("system.admin-group.update"), servers.AdminGroup.Update)
	authenticated.DELETE("/admin-groups/:id", audit("system.admin-group.delete", "admin-group.delete", "admin_group"), authorize("system.admin-group.delete"), servers.AdminGroup.Delete)
	authenticated.GET("/operation-logs", authorize("system.audit-log.read"), servers.AuditLog.ListOperations)
	authenticated.GET("/operation-logs/:id", authorize("system.audit-log.read"), servers.AuditLog.GetOperation)
	authenticated.GET("/login-logs", authorize("system.audit-log.read"), servers.AuditLog.ListLogins)
	if servers.Crypto != nil {
		authenticated.POST("/crypto/encrypt", audit("system.crypto.debug", "crypto.encrypt", "crypto"), authorize("system.crypto.debug"), servers.Crypto.Encrypt)
		authenticated.POST("/crypto/decrypt", audit("system.crypto.debug", "crypto.decrypt", "crypto"), authorize("system.crypto.debug"), servers.Crypto.Decrypt)
	}

	// 平台级主库接口：产品管理与单产品维护通知（不受产品子库状态或维护模式拦截）
	authenticated.GET("/products", authorize("system.product.read"), servers.Product.List)
	authenticated.POST("/products", audit("system.product.create", "product.create", "product"), authorize("system.product.create"), servers.Product.Create)
	authenticated.GET("/products/options", servers.Product.Options)
	authenticated.GET("/products/:id", authorize("system.product.read"), servers.Product.Get)
	authenticated.PATCH("/products/:id", audit("system.product.update", "product.update", "product"), authorize("system.product.update"), servers.Product.Update)
	authenticated.POST("/products/:id/provision", audit("system.product.provision", "product.provision", "product"), authorize("system.product.provision"), servers.Product.Provision)

	authenticated.GET("/maintenance-notices", authorize("system.maintenance.read"), servers.MaintenanceNotice.List)
	authenticated.POST("/maintenance-notices", audit("system.maintenance.create", "maintenance-notice.create", "maintenance_notice"), authorize("system.maintenance.create"), servers.MaintenanceNotice.Create)
	authenticated.PATCH("/maintenance-notices/:id", audit("system.maintenance.update", "maintenance-notice.update", "maintenance_notice"), authorize("system.maintenance.update"), servers.MaintenanceNotice.Update)
	authenticated.DELETE("/maintenance-notices/:id", audit("system.maintenance.delete", "maintenance-notice.delete", "maintenance_notice"), authorize("system.maintenance.delete"), servers.MaintenanceNotice.Delete)

	if servers.OAuthApp != nil {
		authenticated.GET("/oauth-subjects", authorize("system.oauth-app.read"), servers.OAuthApp.ListSubjects)
		authenticated.POST("/oauth-subjects", audit("system.oauth-app.create", "oauth-subject.create", "oauth_subject"), authorize("system.oauth-app.create"), servers.OAuthApp.CreateSubject)
		authenticated.PATCH("/oauth-subjects/:id", audit("system.oauth-app.update", "oauth-subject.update", "oauth_subject"), authorize("system.oauth-app.update"), servers.OAuthApp.UpdateSubject)
		authenticated.DELETE("/oauth-subjects/:id", audit("system.oauth-app.delete", "oauth-subject.delete", "oauth_subject"), authorize("system.oauth-app.delete"), servers.OAuthApp.DeleteSubject)

		authenticated.GET("/oauth-apps", authorize("system.oauth-app.read"), servers.OAuthApp.ListApps)
		authenticated.POST("/oauth-apps", audit("system.oauth-app.create", "oauth-app.create", "oauth_app"), authorize("system.oauth-app.create"), servers.OAuthApp.CreateApp)
		authenticated.GET("/oauth-apps/options", authorize("product.setting.read"), servers.OAuthApp.ListOptions)
		authenticated.PATCH("/oauth-apps/:id", audit("system.oauth-app.update", "oauth-app.update", "oauth_app"), authorize("system.oauth-app.update"), servers.OAuthApp.UpdateApp)
		authenticated.DELETE("/oauth-apps/:id", audit("system.oauth-app.delete", "oauth-app.delete", "oauth_app"), authorize("system.oauth-app.delete"), servers.OAuthApp.DeleteApp)
	}
	if servers.PaymentAccount != nil {
		authenticated.GET("/payment-accounts", authorize("system.payment-account.read"), servers.PaymentAccount.ListAccounts)
		authenticated.POST("/payment-accounts", audit("system.payment-account.create", "payment-account.create", "payment_account"), authorize("system.payment-account.create"), servers.PaymentAccount.CreateAccount)
		authenticated.GET("/payment-accounts/options", authorize("product.setting.read"), servers.PaymentAccount.ListOptions)
		authenticated.PATCH("/payment-accounts/:id", audit("system.payment-account.update", "payment-account.update", "payment_account"), authorize("system.payment-account.update"), servers.PaymentAccount.UpdateAccount)
		authenticated.DELETE("/payment-accounts/:id", audit("system.payment-account.delete", "payment-account.delete", "payment_account"), authorize("system.payment-account.delete"), servers.PaymentAccount.DeleteAccount)
	}

	// 产品域子库接口：严格按 Authenticate -> ResolveProduct -> Authorize 顺序挂载
	productScoped := authenticated.Group("")
	if resolveProduct != nil {
		productScoped.Use(resolveProduct)
	}
	registerProductScopedRoutes(productScoped, servers, middlewares)
}

// registerProductScopedRoutes 注册挂载于产品上下文（X-Product-Key）下的全部产品子库业务路由。
func registerProductScopedRoutes(productScoped *gin.RouterGroup, servers *v1.Servers, middlewares RouteMiddlewares) {
	authorize := middlewares.Authorize
	audit := middlewares.Audit
	productScoped.GET("/product-users", authorize("product.user.read"), servers.ProductUser.List)
	productScoped.POST("/product-users", audit("product.user.create", "product-user.create", "product_user"), authorize("product.user.create"), servers.ProductUser.Create)
	productScoped.GET("/product-users/:id", authorize("product.user.read"), servers.ProductUser.Get)
	productScoped.PATCH("/product-users/:id", audit("product.user.update", "product-user.update", "product_user"), authorize("product.user.update"), servers.ProductUser.Update)
	productScoped.POST("/product-users/:id/reset-password", audit("product.user.reset-password", "product-user.reset-password", "product_user"), authorize("product.user.reset-password"), servers.ProductUser.ResetPassword)
	productScoped.POST("/product-users/:id/cancel", audit("product.user.cancel", "product-user.cancel", "product_user"), authorize("product.user.cancel"), servers.ProductUser.Cancel)
	productScoped.GET("/product-users/:id/operation-logs", authorize("product.user-log.read"), servers.ProductUser.ListOperationLogs)
	productScoped.GET("/product-users/:id/sessions", authorize("product.user-log.read"), servers.ProductUser.ListSessions)
	productScoped.POST("/product-users/:id/sessions/revoke", audit("product.user.kick", "product-user.sessions-revoke", "product_user"), authorize("product.user.kick"), servers.ProductUser.RevokeSessions)
	if servers.ProductSetting != nil {
		productScoped.GET("/product-settings/auth", authorize("product.setting.read"), servers.ProductSetting.GetAuth)
		productScoped.PATCH("/product-settings/auth", audit("product.setting.update", "product-setting.update", "product_setting"), authorize("product.setting.update"), servers.ProductSetting.UpdateAuth)
	}
	if servers.OAuthApp != nil {
		productScoped.GET("/product-settings/oauth", authorize("product.setting.read"), servers.OAuthApp.GetProductSetting)
		productScoped.PATCH("/product-settings/oauth", audit("product.setting.update", "product-oauth-setting.update", "product_oauth_setting"), authorize("product.setting.update"), servers.OAuthApp.UpdateProductSetting)
	}
	if servers.PaymentAccount != nil {
		productScoped.GET("/product-settings/payment-channels", authorize("product.setting.read"), servers.PaymentAccount.GetProductChannels)
		productScoped.PATCH("/product-settings/payment-channels", audit("product.setting.update", "product-payment-channels.update", "product_setting"), authorize("product.setting.update"), servers.PaymentAccount.UpdateProductChannels)
	}

	if servers.Source != nil {
		productScoped.GET("/sources", authorize("product.source.read"), servers.Source.ListSources)
		productScoped.POST("/sources", audit("product.source.create", "source.create", "source"), authorize("product.source.create"), servers.Source.CreateSource)
		productScoped.DELETE("/sources/:id", audit("product.source.delete", "source.delete", "source"), authorize("product.source.delete"), servers.Source.DeleteSource)
		productScoped.GET("/source-stats/daily", authorize("product.analytics.read"), servers.Source.ListDailyStats)
		productScoped.GET("/source-events", authorize("product.analytics.read"), servers.Source.ListEventLogs)
	}
	if servers.Plan != nil {
		productScoped.GET("/membership-plans", authorize("product.plan.membership.read"), servers.Plan.ListMembership)
		productScoped.POST("/membership-plans", audit("product.plan.membership.create", "membership-plan.create", "plan"), authorize("product.plan.membership.create"), servers.Plan.CreateMembership)
		productScoped.GET("/membership-plans/:id", authorize("product.plan.membership.read"), servers.Plan.GetMembership)
		productScoped.PATCH("/membership-plans/:id", audit("product.plan.membership.update", "membership-plan.update", "plan"), authorize("product.plan.membership.update"), servers.Plan.UpdateMembership)
		productScoped.DELETE("/membership-plans/:id", audit("product.plan.membership.delete", "membership-plan.delete", "plan"), authorize("product.plan.membership.delete"), servers.Plan.DeleteMembership)

		productScoped.GET("/points-plans", authorize("product.plan.points.read"), servers.Plan.ListPoints)
		productScoped.POST("/points-plans", audit("product.plan.points.create", "points-plan.create", "plan"), authorize("product.plan.points.create"), servers.Plan.CreatePoints)
		productScoped.GET("/points-plans/:id", authorize("product.plan.points.read"), servers.Plan.GetPoints)
		productScoped.PATCH("/points-plans/:id", audit("product.plan.points.update", "points-plan.update", "plan"), authorize("product.plan.points.update"), servers.Plan.UpdatePoints)
		productScoped.DELETE("/points-plans/:id", audit("product.plan.points.delete", "points-plan.delete", "plan"), authorize("product.plan.points.delete"), servers.Plan.DeletePoints)
	}
	if servers.Coupon != nil {
		productScoped.GET("/coupons", authorize("product.coupon.read"), servers.Coupon.List)
		productScoped.POST("/coupons", audit("product.coupon.create", "coupon.create", "coupon"), authorize("product.coupon.create"), servers.Coupon.Create)
		productScoped.GET("/coupons/:id", authorize("product.coupon.read"), servers.Coupon.Get)
		productScoped.PATCH("/coupons/:id", audit("product.coupon.update", "coupon.update", "coupon"), authorize("product.coupon.update"), servers.Coupon.Update)
		productScoped.DELETE("/coupons/:id", audit("product.coupon.delete", "coupon.delete", "coupon"), authorize("product.coupon.delete"), servers.Coupon.Delete)
		productScoped.POST("/coupons/:id/grant", audit("product.coupon.grant", "coupon.grant", "coupon"), authorize("product.coupon.grant"), servers.Coupon.Grant)
		productScoped.GET("/user-coupons", authorize("product.coupon.read"), servers.Coupon.ListUserCoupons)
		productScoped.POST("/user-coupons/:id/revoke", audit("product.coupon.update", "user-coupon.revoke", "user_coupon"), authorize("product.coupon.update"), servers.Coupon.RevokeUserCoupon)
		productScoped.GET("/coupon-usages", authorize("product.coupon.read"), servers.Coupon.ListUsages)
	}
	if servers.Membership != nil {
		productScoped.GET("/product-users/:id/membership", authorize("product.membership.read"), servers.Membership.GetUserMembership)
		productScoped.GET("/membership-grants", authorize("product.membership.read"), servers.Membership.ListGrants)
		productScoped.POST("/membership-grants", audit("product.membership.grant", "membership-grant.create", "membership_grant"), authorize("product.membership.grant"), servers.Membership.GrantByAdmin)
		productScoped.POST("/membership-grants/:id/revoke", audit("product.membership.revoke", "membership-grant.revoke", "membership_grant"), authorize("product.membership.revoke"), servers.Membership.RevokeGrant)
	}
	if servers.Order != nil {
		productScoped.GET("/orders", authorize("product.order.read"), servers.Order.ListOrders)
		productScoped.GET("/orders/:id", authorize("product.order.read"), servers.Order.GetOrder)
		productScoped.GET("/temp-orders", authorize("product.order.read"), servers.Order.ListTempOrders)
		productScoped.POST("/temp-orders/:id/sync-pay", audit("product.order.refund", "temp-order.sync-pay", "order"), authorize("product.order.refund"), servers.Order.SyncTempOrderPay)
		productScoped.POST("/orders/:id/refund", audit("product.order.refund", "order.refund", "order"), authorize("product.order.refund"), servers.Order.RefundOrder)
		productScoped.POST("/orders/:id/retry-fulfill", audit("product.order.refund", "order.retry-fulfill", "order"), authorize("product.order.refund"), servers.Order.RetryFulfill)
		productScoped.GET("/order-refunds", authorize("product.order.read"), servers.Order.ListRefunds)
		productScoped.GET("/product-settings/payment-callback", authorize("product.order.callback"), servers.Order.GetPaymentCallbackSetting)
		productScoped.PATCH("/product-settings/payment-callback", audit("product.order.callback", "payment-callback-setting.update", "product_setting"), authorize("product.order.callback"), servers.Order.UpdatePaymentCallbackSetting)
		productScoped.GET("/order-callbacks", authorize("product.order.callback"), servers.Order.ListCallbacks)
		productScoped.POST("/order-callbacks/:id/retry", audit("product.order.callback", "order-callback.retry", "order_callback"), authorize("product.order.callback"), servers.Order.RetryCallback)
	}
}
