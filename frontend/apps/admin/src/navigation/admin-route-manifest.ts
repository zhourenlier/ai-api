import type { Component } from 'vue';
import type { RouteMeta, RouteComponent } from 'vue-router';
import { Document, Grid, Setting, Tickets, User } from '@element-plus/icons-vue';

export type AdminRouteKey =
  | 'login'
  | 'dashboard'
  | 'admins'
  | 'groups'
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
  menu?: { group: '审计' | '系统'; icon: Component };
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
