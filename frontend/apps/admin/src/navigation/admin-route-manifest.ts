import type { Component } from 'vue';
import type { RouteMeta, RouteComponent } from 'vue-router';
import {
  Bell,
  Box,
  Coin,
  DataAnalysis,
  Document,
  Grid,
  Key,
  Lock,
  Connection,
  Medal,
  Message,
  Promotion,
  Setting,
  ShoppingCart,
  Tickets,
  User,
  Avatar,
} from '@element-plus/icons-vue';

export type AdminRouteKey =
  | 'login'
  | 'dashboard'
  | 'products'
  | 'maintenanceNotices'
  | 'productUsers'
  | 'productOAuthSettings'
  | 'smsLogs'
  | 'sources'
  | 'sourceAnalytics'
  | 'membershipPlans'
  | 'pointsPlans'
  | 'coupons'
  | 'membershipGrants'
  | 'points'
  | 'orders'
  | 'admins'
  | 'groups'
  | 'securityCenter'
  | 'oauthApps'
  | 'paymentAccounts'
  | 'cryptoDebug'
  | 'operationLogs'
  | 'loginLogs'
  | 'forbidden'
  | 'notFound';

export interface AdminRouteManifestEntry {
  key: AdminRouteKey;
  name: string;
  path: string;
  title: string;
  component: () => Promise<{ default: RouteComponent }>;
  menu?: { group: '产品' | '套餐' | '审计' | '系统'; icon: Component };
  meta?: Pick<RouteMeta, 'public' | 'requiresAuth' | 'requiredPermissions'>;
}

export const ADMIN_ROUTE_MANIFEST: Record<AdminRouteKey, AdminRouteManifestEntry> = {
  login: {
    key: 'login',
    component: () => import('../modules/auth/LoginPage.vue'),
    name: 'login',
    path: '/login',
    title: '登录',
    meta: { public: true },
  },
  dashboard: {
    key: 'dashboard',
    component: () => import('../modules/dashboard/DashboardPage.vue'),
    menu: { group: '系统', icon: Grid },
    name: 'dashboard',
    path: '/dashboard',
    title: '工作台',
    meta: { requiresAuth: true, requiredPermissions: [] },
  },
  products: {
    key: 'products',
    component: () => import('../modules/product/ProductsPage.vue'),
    menu: { group: '产品', icon: Box },
    name: 'products',
    path: '/products',
    title: '产品管理',
    meta: { requiresAuth: true, requiredPermissions: ['system.product.read'] },
  },
  maintenanceNotices: {
    key: 'maintenanceNotices',
    component: () => import('../modules/maintenance/MaintenanceNoticesPage.vue'),
    menu: { group: '产品', icon: Bell },
    name: 'maintenanceNotices',
    path: '/maintenance-notices',
    title: '维护通知',
    meta: { requiresAuth: true, requiredPermissions: ['system.maintenance.read'] },
  },
  productUsers: {
    key: 'productUsers',
    component: () => import('../modules/product-user/ProductUsersPage.vue'),
    menu: { group: '产品', icon: Avatar },
    name: 'productUsers',
    path: '/product-users',
    title: '产品用户',
    meta: { requiresAuth: true, requiredPermissions: ['product.user.read'] },
  },
  productOAuthSettings: {
    key: 'productOAuthSettings',
    component: () => import('../modules/oauth/ProductOAuthSettingsPage.vue'),
    menu: { group: '产品', icon: Connection },
    name: 'productOAuthSettings',
    path: '/product-oauth-settings',
    title: '第三方登录',
    meta: { requiresAuth: true, requiredPermissions: ['product.setting.read'] },
  },
  smsLogs: {
    key: 'smsLogs',
    component: () => import('../modules/sms/SmsLogsPage.vue'),
    menu: { group: '产品', icon: Message },
    name: 'smsLogs',
    path: '/sms-logs',
    title: '短信记录',
    meta: { requiresAuth: true, requiredPermissions: ['product.sms.read'] },
  },
  sources: {
    key: 'sources',
    component: () => import('../modules/source/SourcesPage.vue'),
    menu: { group: '产品', icon: Promotion },
    name: 'sources',
    path: '/sources',
    title: '推广渠道',
    meta: { requiresAuth: true, requiredPermissions: ['product.source.read'] },
  },
  sourceAnalytics: {
    key: 'sourceAnalytics',
    component: () => import('../modules/source/SourceAnalyticsPage.vue'),
    menu: { group: '产品', icon: DataAnalysis },
    name: 'sourceAnalytics',
    path: '/source-analytics',
    title: '事件统计',
    meta: { requiresAuth: true, requiredPermissions: ['product.analytics.read'] },
  },
  membershipPlans: {
    key: 'membershipPlans',
    component: () => import('../modules/plan/MembershipPlansPage.vue'),
    menu: { group: '套餐', icon: Medal },
    name: 'membershipPlans',
    path: '/plans/membership',
    title: '会员套餐',
    meta: { requiresAuth: true, requiredPermissions: ['product.plan.membership.read'] },
  },
  pointsPlans: {
    key: 'pointsPlans',
    component: () => import('../modules/plan/PointsPlansPage.vue'),
    menu: { group: '套餐', icon: Coin },
    name: 'pointsPlans',
    path: '/plans/points',
    title: '积分套餐',
    meta: { requiresAuth: true, requiredPermissions: ['product.plan.points.read'] },
  },
  coupons: {
    key: 'coupons',
    component: () => import('../modules/coupon/CouponsPage.vue'),
    menu: { group: '套餐', icon: Tickets },
    name: 'coupons',
    path: '/coupons',
    title: '优惠券管理',
    meta: { requiresAuth: true, requiredPermissions: ['product.coupon.read'] },
  },
  membershipGrants: {
    key: 'membershipGrants',
    component: () => import('../modules/membership/MembershipGrantsPage.vue'),
    menu: { group: '套餐', icon: Medal },
    name: 'membershipGrants',
    path: '/membership-grants',
    title: '会员授权',
    meta: { requiresAuth: true, requiredPermissions: ['product.membership.read'] },
  },
  points: {
    key: 'points',
    component: () => import('../modules/point/PointsPage.vue'),
    menu: { group: '套餐', icon: Coin },
    name: 'points',
    path: '/points',
    title: '会员积分',
    meta: { requiresAuth: true, requiredPermissions: ['product.points.read'] },
  },
  orders: {
    key: 'orders',
    component: () => import('../modules/order/OrdersPage.vue'),
    menu: { group: '套餐', icon: ShoppingCart },
    name: 'orders',
    path: '/orders',
    title: '订单与回调',
    meta: { requiresAuth: true, requiredPermissions: ['product.order.read'] },
  },
  admins: {
    key: 'admins',
    component: () => import('../modules/system/AdminsPage.vue'),
    menu: { group: '系统', icon: User },
    name: 'admins',
    path: '/admins',
    title: '管理员',
    meta: { requiresAuth: true, requiredPermissions: ['system.admin.read'] },
  },
  groups: {
    key: 'groups',
    component: () => import('../modules/system/GroupsPage.vue'),
    menu: { group: '系统', icon: Setting },
    name: 'groups',
    path: '/groups',
    title: '管理员组',
    meta: { requiresAuth: true, requiredPermissions: ['system.admin-group.read'] },
  },
  securityCenter: {
    key: 'securityCenter',
    component: () => import('../modules/security/SecurityCenterPage.vue'),
    menu: { group: '系统', icon: Key },
    name: 'securityCenter',
    path: '/security',
    title: '账号安全',
    meta: { requiresAuth: true, requiredPermissions: [] },
  },
  oauthApps: {
    key: 'oauthApps',
    component: () => import('../modules/oauth/OAuthAppsPage.vue'),
    menu: { group: '系统', icon: Connection },
    name: 'oauthApps',
    path: '/oauth-apps',
    title: '第三方账号池',
    meta: { requiresAuth: true, requiredPermissions: ['system.oauth-app.read'] },
  },
  paymentAccounts: {
    key: 'paymentAccounts',
    component: () => import('../modules/payment/PaymentAccountsPage.vue'),
    menu: { group: '系统', icon: Coin },
    name: 'paymentAccounts',
    path: '/payment-accounts',
    title: '支付账号与渠道',
    meta: { requiresAuth: true, requiredPermissions: ['system.payment-account.read'] },
  },
  cryptoDebug: {
    key: 'cryptoDebug',
    component: () => import('../modules/crypto/CryptoDebugPage.vue'),
    menu: { group: '系统', icon: Lock },
    name: 'cryptoDebug',
    path: '/crypto-debug',
    title: '加解密调试',
    meta: { requiresAuth: true, requiredPermissions: ['system.crypto.debug'] },
  },
  operationLogs: {
    key: 'operationLogs',
    component: () => import('../modules/audit/OperationLogsPage.vue'),
    menu: { group: '审计', icon: Tickets },
    name: 'operationLogs',
    path: '/operation-logs',
    title: '操作日志',
    meta: { requiresAuth: true, requiredPermissions: ['system.audit-log.read'] },
  },
  loginLogs: {
    key: 'loginLogs',
    component: () => import('../modules/audit/LoginLogsPage.vue'),
    menu: { group: '审计', icon: Document },
    name: 'loginLogs',
    path: '/login-logs',
    title: '登录日志',
    meta: { requiresAuth: true, requiredPermissions: ['system.audit-log.read'] },
  },
  forbidden: {
    key: 'forbidden',
    component: () => import('../modules/system/ForbiddenPage.vue'),
    name: 'forbidden',
    path: '/403',
    title: '无访问权限',
    meta: { requiresAuth: true },
  },
  notFound: {
    key: 'notFound',
    component: () => import('../modules/system/NotFoundPage.vue'),
    name: 'notFound',
    path: '/:pathMatch(.*)*',
    title: '页面不存在',
    meta: { requiresAuth: true },
  },
};
