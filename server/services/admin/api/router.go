// Package api 负责按 OpenAPI 契约与零信任权限边界组织管理端路由分组及中间件挂载顺序。
package api

import (
	"github.com/gin-gonic/gin"
	"project.com/pkg/httpmw"
	"project.com/pkg/httpx"
	v1 "project.com/services/admin/api/v1"
)

// RouteMiddlewares 聚合管理端路由所需的认证、授权、审计、产品上下文解析与产品数据范围校验中间件。
type RouteMiddlewares struct {
	Authenticate      gin.HandlerFunc
	Authorize         func(string) gin.HandlerFunc
	Audit             func(string, string, string) gin.HandlerFunc
	ResolveProduct    gin.HandlerFunc
	CheckProductScope gin.HandlerFunc
	RateLimit         gin.HandlerFunc
}

// authorizeOrNoop 返回单路由权限校验构造函数；当未注入 Authorize（如局部单测）时安全回退为空放行中间件。
func (m RouteMiddlewares) authorizeOrNoop() func(string) gin.HandlerFunc {
	if m.Authorize != nil {
		return m.Authorize
	}
	return func(string) gin.HandlerFunc {
		return func(ctx *gin.Context) { ctx.Next() }
	}
}

// auditAuth 按 Audit -> Authorize -> Handler 固定顺序组合写操作路由链，保证权限码唯一声明且审计包裹权限拒绝。
func (m RouteMiddlewares) auditAuth(permission, action, targetType string, handler gin.HandlerFunc) []gin.HandlerFunc {
	chain := make([]gin.HandlerFunc, 0, 3)
	if m.Audit != nil {
		chain = append(chain, m.Audit(permission, action, targetType))
	}
	if m.Authorize != nil && permission != "" {
		chain = append(chain, m.Authorize(permission))
	}
	chain = append(chain, handler)
	return chain
}

// RegisterRoutes 按免登公开、必登平台主库域与必登产品子库域三层边界注册管理端全部路由。
func RegisterRoutes(
	router *gin.Engine,
	health *httpmw.Health,
	servers *v1.Servers,
	middlewares RouteMiddlewares,
) {
	base := router.Group("/admin/v1")
	registerPublicRoutes(router, base, health, servers, middlewares.RateLimit)
	if servers == nil {
		return
	}

	authenticated := base.Group("")
	if middlewares.Authenticate != nil {
		authenticated.Use(middlewares.Authenticate)
	}
	registerPlatformAuthRoutes(authenticated, router, servers, middlewares)

	productScoped := authenticated.Group("")
	if middlewares.ResolveProduct != nil {
		productScoped.Use(middlewares.ResolveProduct)
	}
	if middlewares.CheckProductScope != nil {
		productScoped.Use(middlewares.CheckProductScope)
	}
	registerProductScopedAuthRoutes(productScoped, servers, middlewares)
}

// registerPublicRoutes 注册管理端无需登录授权的公开路由（健康检查与管理员登录，登录挂载限流）。
func registerPublicRoutes(router *gin.Engine, base *gin.RouterGroup, health *httpmw.Health, servers *v1.Servers, rateLimit gin.HandlerFunc) {
	healthHandler := func(ctx *gin.Context) {
		httpx.Success(ctx, struct {
			Service string `json:"service"`
		}{Service: health.Service()}, "service is healthy")
	}
	router.GET("/health", healthHandler)
	router.GET("/admin/v1/health", healthHandler)

	if servers != nil && servers.Auth != nil {
		if rateLimit != nil {
			base.POST("/auth/login", rateLimit, servers.Auth.Login)
			base.POST("/auth/login/totp", rateLimit, servers.Auth.LoginTotp)
		} else {
			base.POST("/auth/login", servers.Auth.Login)
			base.POST("/auth/login/totp", servers.Auth.LoginTotp)
		}
	}
}

// registerPlatformAuthRoutes 注册必须登录认证的平台级主库管理路由（不受产品子库状态或维护模式拦截）。
func registerPlatformAuthRoutes(
	authenticated *gin.RouterGroup,
	router *gin.Engine,
	servers *v1.Servers,
	middlewares RouteMiddlewares,
) {
	authorize := middlewares.authorizeOrNoop()
	if servers.Auth != nil {
		authenticated.POST("/auth/logout", servers.Auth.Logout)
		authenticated.GET("/auth/me", servers.Auth.Me)
		authenticated.GET("/auth/security", servers.Auth.GetMySecurity)
		authenticated.POST("/auth/password", middlewares.auditAuth("", "admin.change-password", "admin_security", servers.Auth.ChangeMyPassword)...)
		authenticated.POST("/auth/security/totp/setup", middlewares.auditAuth("", "admin.totp-setup", "admin_security", servers.Auth.SetupMyTOTP)...)
		authenticated.POST("/auth/security/totp/enable", middlewares.auditAuth("", "admin.totp-enable", "admin_security", servers.Auth.EnableMyTOTP)...)
		authenticated.POST("/auth/security/totp/disable", middlewares.auditAuth("", "admin.totp-disable", "admin_security", servers.Auth.DisableMyTOTP)...)
	}
	if middlewares.RateLimit != nil {
		authenticated.POST("/batch/query", middlewares.RateLimit, v1.NewBatchQueryHandler(router))
	} else {
		authenticated.POST("/batch/query", v1.NewBatchQueryHandler(router))
	}
	if servers.Permission != nil {
		authenticated.GET("/permissions", authorize("system.permission.read"), servers.Permission.List)
	}
	if servers.Admin != nil {
		authenticated.GET("/admins", authorize("system.admin.read"), servers.Admin.List)
		authenticated.POST("/admins", middlewares.auditAuth("system.admin.create", "admin.create", "admin", servers.Admin.Create)...)
		authenticated.GET("/admins/:id", authorize("system.admin.read"), servers.Admin.Get)
		authenticated.PATCH("/admins/:id", middlewares.auditAuth("system.admin.update", "admin.update", "admin", servers.Admin.Update)...)
		authenticated.DELETE("/admins/:id", middlewares.auditAuth("system.admin.delete", "admin.delete", "admin", servers.Admin.Delete)...)
		authenticated.POST("/admins/:id/reset-password", middlewares.auditAuth("system.admin.update", "admin.reset-password", "admin", servers.Admin.ResetPassword)...)
		authenticated.POST("/admins/:id/reset-totp", middlewares.auditAuth("system.admin.update", "admin.reset-totp", "admin", servers.Admin.ResetTOTP)...)
		authenticated.POST("/admins/:id/unlock", middlewares.auditAuth("system.admin.update", "admin.unlock", "admin", servers.Admin.Unlock)...)
	}
	if servers.AdminGroup != nil {
		authenticated.GET("/admin-groups", authorize("system.admin-group.read"), servers.AdminGroup.List)
		authenticated.POST("/admin-groups", middlewares.auditAuth("system.admin-group.create", "admin-group.create", "admin_group", servers.AdminGroup.Create)...)
		authenticated.PATCH("/admin-groups/:id", middlewares.auditAuth("system.admin-group.update", "admin-group.update", "admin_group", servers.AdminGroup.Update)...)
		authenticated.DELETE("/admin-groups/:id", middlewares.auditAuth("system.admin-group.delete", "admin-group.delete", "admin_group", servers.AdminGroup.Delete)...)
	}
	if servers.AuditLog != nil {
		authenticated.GET("/operation-logs", authorize("system.audit-log.read"), servers.AuditLog.ListOperations)
		authenticated.GET("/operation-logs/:id", authorize("system.audit-log.read"), servers.AuditLog.GetOperation)
		authenticated.GET("/login-logs", authorize("system.audit-log.read"), servers.AuditLog.ListLogins)
	}
	if servers.Crypto != nil {
		authenticated.POST("/crypto/encrypt", middlewares.auditAuth("system.crypto.debug", "crypto.encrypt", "crypto", servers.Crypto.Encrypt)...)
		authenticated.POST("/crypto/decrypt", middlewares.auditAuth("system.crypto.debug", "crypto.decrypt", "crypto", servers.Crypto.Decrypt)...)
	}
	if servers.Product != nil {
		authenticated.GET("/products", authorize("system.product.read"), servers.Product.List)
		authenticated.POST("/products", middlewares.auditAuth("system.product.create", "product.create", "product", servers.Product.Create)...)
		authenticated.GET("/products/options", servers.Product.Options)
		authenticated.GET("/products/:id", authorize("system.product.read"), servers.Product.Get)
		authenticated.PATCH("/products/:id", middlewares.auditAuth("system.product.update", "product.update", "product", servers.Product.Update)...)
		authenticated.POST("/products/:id/provision", middlewares.auditAuth("system.product.provision", "product.provision", "product", servers.Product.Provision)...)
	}
	if servers.MaintenanceNotice != nil {
		authenticated.GET("/maintenance-notices", authorize("system.maintenance.read"), servers.MaintenanceNotice.List)
		authenticated.POST("/maintenance-notices", middlewares.auditAuth("system.maintenance.create", "maintenance-notice.create", "maintenance_notice", servers.MaintenanceNotice.Create)...)
		authenticated.PATCH("/maintenance-notices/:id", middlewares.auditAuth("system.maintenance.update", "maintenance-notice.update", "maintenance_notice", servers.MaintenanceNotice.Update)...)
		authenticated.DELETE("/maintenance-notices/:id", middlewares.auditAuth("system.maintenance.delete", "maintenance-notice.delete", "maintenance_notice", servers.MaintenanceNotice.Delete)...)
	}
	if servers.OAuthApp != nil {
		authenticated.GET("/oauth-subjects", authorize("system.oauth-app.read"), servers.OAuthApp.ListSubjects)
		authenticated.POST("/oauth-subjects", middlewares.auditAuth("system.oauth-app.create", "oauth-subject.create", "oauth_subject", servers.OAuthApp.CreateSubject)...)
		authenticated.PATCH("/oauth-subjects/:id", middlewares.auditAuth("system.oauth-app.update", "oauth-subject.update", "oauth_subject", servers.OAuthApp.UpdateSubject)...)
		authenticated.DELETE("/oauth-subjects/:id", middlewares.auditAuth("system.oauth-app.delete", "oauth-subject.delete", "oauth_subject", servers.OAuthApp.DeleteSubject)...)

		authenticated.GET("/oauth-apps", authorize("system.oauth-app.read"), servers.OAuthApp.ListApps)
		authenticated.POST("/oauth-apps", middlewares.auditAuth("system.oauth-app.create", "oauth-app.create", "oauth_app", servers.OAuthApp.CreateApp)...)
		authenticated.GET("/oauth-apps/options", authorize("product.setting.read"), servers.OAuthApp.ListOptions)
		authenticated.PATCH("/oauth-apps/:id", middlewares.auditAuth("system.oauth-app.update", "oauth-app.update", "oauth_app", servers.OAuthApp.UpdateApp)...)
		authenticated.DELETE("/oauth-apps/:id", middlewares.auditAuth("system.oauth-app.delete", "oauth-app.delete", "oauth_app", servers.OAuthApp.DeleteApp)...)
	}
	if servers.Dashboard != nil {
		authenticated.GET("/dashboard/platform", authorize("system.dashboard.read"), servers.Dashboard.GetPlatform)
	}
	if servers.PaymentAccount != nil {
		authenticated.GET("/payment-accounts", authorize("system.payment-account.read"), servers.PaymentAccount.ListAccounts)
		authenticated.POST("/payment-accounts", middlewares.auditAuth("system.payment-account.create", "payment-account.create", "payment_account", servers.PaymentAccount.CreateAccount)...)
		authenticated.GET("/payment-accounts/options", authorize("product.setting.read"), servers.PaymentAccount.ListOptions)
		authenticated.PATCH("/payment-accounts/:id", middlewares.auditAuth("system.payment-account.update", "payment-account.update", "payment_account", servers.PaymentAccount.UpdateAccount)...)
		authenticated.DELETE("/payment-accounts/:id", middlewares.auditAuth("system.payment-account.delete", "payment-account.delete", "payment_account", servers.PaymentAccount.DeleteAccount)...)
	}
}

// registerProductScopedAuthRoutes 注册挂载于产品上下文（X-Product-Key）下的全部产品子库必登业务路由。
func registerProductScopedAuthRoutes(productScoped *gin.RouterGroup, servers *v1.Servers, middlewares RouteMiddlewares) {
	authorize := middlewares.authorizeOrNoop()
	if servers.Dashboard != nil {
		productScoped.GET("/dashboard/product", authorize("product.dashboard.read"), servers.Dashboard.GetProduct)
	}
	if servers.ProductUser != nil {
		productScoped.GET("/product-users", authorize("product.user.read"), servers.ProductUser.List)
		productScoped.POST("/product-users", middlewares.auditAuth("product.user.create", "product-user.create", "product_user", servers.ProductUser.Create)...)
		productScoped.GET("/product-users/:id", authorize("product.user.read"), servers.ProductUser.Get)
		productScoped.PATCH("/product-users/:id", middlewares.auditAuth("product.user.update", "product-user.update", "product_user", servers.ProductUser.Update)...)
		productScoped.POST("/product-users/:id/reset-password", middlewares.auditAuth("product.user.reset-password", "product-user.reset-password", "product_user", servers.ProductUser.ResetPassword)...)
		productScoped.POST("/product-users/:id/cancel", middlewares.auditAuth("product.user.cancel", "product-user.cancel", "product_user", servers.ProductUser.Cancel)...)
		productScoped.GET("/product-users/:id/operation-logs", authorize("product.user-log.read"), servers.ProductUser.ListOperationLogs)
		productScoped.GET("/product-users/:id/sessions", authorize("product.user-log.read"), servers.ProductUser.ListSessions)
		productScoped.POST("/product-users/:id/sessions/revoke", middlewares.auditAuth("product.user.kick", "product-user.sessions-revoke", "product_user", servers.ProductUser.RevokeSessions)...)
	}
	if servers.ProductSetting != nil {
		productScoped.GET("/product-settings/auth", authorize("product.setting.read"), servers.ProductSetting.GetAuth)
		productScoped.PATCH("/product-settings/auth", middlewares.auditAuth("product.setting.update", "product-setting.update", "product_setting", servers.ProductSetting.UpdateAuth)...)
	}
	if servers.SMS != nil {
		productScoped.GET("/sms-logs", authorize("product.sms.read"), servers.SMS.ListLogs)
		productScoped.GET("/product-settings/sms", authorize("product.setting.read"), servers.SMS.GetSetting)
		productScoped.PATCH("/product-settings/sms", middlewares.auditAuth("product.setting.update", "product-sms-setting.update", "product_setting", servers.SMS.UpdateSetting)...)
	}
	if servers.OAuthApp != nil {
		productScoped.GET("/product-settings/oauth", authorize("product.setting.read"), servers.OAuthApp.GetProductSetting)
		productScoped.PATCH("/product-settings/oauth", middlewares.auditAuth("product.setting.update", "product-oauth-setting.update", "product_oauth_setting", servers.OAuthApp.UpdateProductSetting)...)
	}
	if servers.PaymentAccount != nil {
		productScoped.GET("/product-settings/payment-channels", authorize("product.setting.read"), servers.PaymentAccount.GetProductChannels)
		productScoped.PATCH("/product-settings/payment-channels", middlewares.auditAuth("product.setting.update", "product-payment-channels.update", "product_setting", servers.PaymentAccount.UpdateProductChannels)...)
	}
	if servers.Source != nil {
		productScoped.GET("/sources", authorize("product.source.read"), servers.Source.ListSources)
		productScoped.POST("/sources", middlewares.auditAuth("product.source.create", "source.create", "source", servers.Source.CreateSource)...)
		productScoped.DELETE("/sources/:id", middlewares.auditAuth("product.source.delete", "source.delete", "source", servers.Source.DeleteSource)...)
		productScoped.GET("/source-stats/daily", authorize("product.analytics.read"), servers.Source.ListDailyStats)
		productScoped.GET("/source-events", authorize("product.analytics.read"), servers.Source.ListEventLogs)
	}
	if servers.Plan != nil {
		productScoped.GET("/membership-plans", authorize("product.plan.membership.read"), servers.Plan.ListMembership)
		productScoped.POST("/membership-plans", middlewares.auditAuth("product.plan.membership.create", "membership-plan.create", "plan", servers.Plan.CreateMembership)...)
		productScoped.GET("/membership-plans/:id", authorize("product.plan.membership.read"), servers.Plan.GetMembership)
		productScoped.PATCH("/membership-plans/:id", middlewares.auditAuth("product.plan.membership.update", "membership-plan.update", "plan", servers.Plan.UpdateMembership)...)
		productScoped.DELETE("/membership-plans/:id", middlewares.auditAuth("product.plan.membership.delete", "membership-plan.delete", "plan", servers.Plan.DeleteMembership)...)

		productScoped.GET("/points-plans", authorize("product.plan.points.read"), servers.Plan.ListPoints)
		productScoped.POST("/points-plans", middlewares.auditAuth("product.plan.points.create", "points-plan.create", "plan", servers.Plan.CreatePoints)...)
		productScoped.GET("/points-plans/:id", authorize("product.plan.points.read"), servers.Plan.GetPoints)
		productScoped.PATCH("/points-plans/:id", middlewares.auditAuth("product.plan.points.update", "points-plan.update", "plan", servers.Plan.UpdatePoints)...)
		productScoped.DELETE("/points-plans/:id", middlewares.auditAuth("product.plan.points.delete", "points-plan.delete", "plan", servers.Plan.DeletePoints)...)
	}
	if servers.Coupon != nil {
		productScoped.GET("/coupons", authorize("product.coupon.read"), servers.Coupon.List)
		productScoped.POST("/coupons", middlewares.auditAuth("product.coupon.create", "coupon.create", "coupon", servers.Coupon.Create)...)
		productScoped.GET("/coupons/:id", authorize("product.coupon.read"), servers.Coupon.Get)
		productScoped.PATCH("/coupons/:id", middlewares.auditAuth("product.coupon.update", "coupon.update", "coupon", servers.Coupon.Update)...)
		productScoped.DELETE("/coupons/:id", middlewares.auditAuth("product.coupon.delete", "coupon.delete", "coupon", servers.Coupon.Delete)...)
		productScoped.POST("/coupons/:id/grant", middlewares.auditAuth("product.coupon.grant", "coupon.grant", "coupon", servers.Coupon.Grant)...)
		productScoped.GET("/user-coupons", authorize("product.coupon.read"), servers.Coupon.ListUserCoupons)
		productScoped.POST("/user-coupons/:id/revoke", middlewares.auditAuth("product.coupon.update", "user-coupon.revoke", "user_coupon", servers.Coupon.RevokeUserCoupon)...)
		productScoped.GET("/coupon-usages", authorize("product.coupon.read"), servers.Coupon.ListUsages)
	}
	if servers.Membership != nil {
		productScoped.GET("/product-users/:id/membership", authorize("product.membership.read"), servers.Membership.GetUserMembership)
		productScoped.GET("/membership-grants", authorize("product.membership.read"), servers.Membership.ListGrants)
		productScoped.POST("/membership-grants", middlewares.auditAuth("product.membership.grant", "membership-grant.create", "membership_grant", servers.Membership.GrantByAdmin)...)
		productScoped.POST("/membership-grants/:id/revoke", middlewares.auditAuth("product.membership.revoke", "membership-grant.revoke", "membership_grant", servers.Membership.RevokeGrant)...)
	}
	if servers.Order != nil {
		productScoped.GET("/orders", authorize("product.order.read"), servers.Order.ListOrders)
		productScoped.GET("/orders/:id", authorize("product.order.read"), servers.Order.GetOrder)
		productScoped.GET("/temp-orders", authorize("product.order.read"), servers.Order.ListTempOrders)
		productScoped.POST("/temp-orders/:id/sync-pay", middlewares.auditAuth("product.order.refund", "temp-order.sync-pay", "order", servers.Order.SyncTempOrderPay)...)
		productScoped.POST("/orders/:id/refund", middlewares.auditAuth("product.order.refund", "order.refund", "order", servers.Order.RefundOrder)...)
		productScoped.POST("/orders/:id/retry-fulfill", middlewares.auditAuth("product.order.refund", "order.retry-fulfill", "order", servers.Order.RetryFulfill)...)
		productScoped.GET("/order-refunds", authorize("product.order.read"), servers.Order.ListRefunds)
		productScoped.GET("/product-settings/payment-callback", authorize("product.order.callback"), servers.Order.GetPaymentCallbackSetting)
		productScoped.PATCH("/product-settings/payment-callback", middlewares.auditAuth("product.order.callback", "payment-callback-setting.update", "product_setting", servers.Order.UpdatePaymentCallbackSetting)...)
		productScoped.GET("/order-callbacks", authorize("product.order.callback"), servers.Order.ListCallbacks)
		productScoped.POST("/order-callbacks/:id/retry", middlewares.auditAuth("product.order.callback", "order-callback.retry", "order_callback", servers.Order.RetryCallback)...)
	}
	if servers.Point != nil {
		productScoped.GET("/product-settings/points", authorize("product.setting.read"), servers.Point.GetSetting)
		productScoped.PATCH("/product-settings/points", middlewares.auditAuth("product.setting.update", "product-points-setting.update", "product_setting", servers.Point.UpdateSetting)...)
		productScoped.GET("/product-users/:id/points", authorize("product.points.read"), servers.Point.GetUserPoints)
		productScoped.POST("/point-grants", middlewares.auditAuth("product.points.grant", "point-grant.create", "user_point", servers.Point.GrantByAdmin)...)
		productScoped.POST("/point-deductions", middlewares.auditAuth("product.points.deduct", "point-deduction.create", "user_point", servers.Point.DeductByAdmin)...)
		productScoped.GET("/point-ops", authorize("product.points.read"), servers.Point.ListOps)
		productScoped.POST("/point-ops/:id/requeue", middlewares.auditAuth("product.points.grant", "point-op.requeue", "user_point_op", servers.Point.RequeueOp)...)
		productScoped.GET("/point-logs", authorize("product.points.read"), servers.Point.ListLogs)
	}
}
