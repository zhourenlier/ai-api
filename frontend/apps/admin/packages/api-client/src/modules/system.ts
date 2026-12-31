/**
 * 模块说明：Admin SDK 系统管理模块（健康检查、认证登录、管理员/权限组 CRUD 与审计日志查询）。
 */
import type {
  Admin,
  AdminClient,
  AdminGroup,
  AdminPage,
  AdminSecurityStatus,
  ClientRequestOptions,
  HealthData,
  LoginLogPage,
  LoginResult,
  OperationLog,
  OperationLogPage,
  Permission,
  Principal,
  TotpSetup,
} from '../types';
import { appendQuery } from './query';

export type AdminRequestFn = <T>(path: string, options?: ClientRequestOptions) => Promise<T>;

export type AdminSystemMethods = Pick<
  AdminClient,
  | 'getHealth'
  | 'login'
  | 'loginTotp'
  | 'logout'
  | 'me'
  | 'getMySecurity'
  | 'changeMyPassword'
  | 'setupMyTotp'
  | 'enableMyTotp'
  | 'disableMyTotp'
  | 'listPermissions'
  | 'listAdmins'
  | 'createAdmin'
  | 'updateAdmin'
  | 'deleteAdmin'
  | 'resetAdminPassword'
  | 'resetAdminTotp'
  | 'unlockAdmin'
  | 'listAdminGroups'
  | 'createAdminGroup'
  | 'updateAdminGroup'
  | 'deleteAdminGroup'
  | 'listOperationLogs'
  | 'getOperationLog'
  | 'listLoginLogs'
>;

/** 构建管理端系统认证、RBAC 与审计日志接口集。 */
export function createAdminSystemModule(request: AdminRequestFn): AdminSystemMethods {
  return {
    getHealth: (opts) => request<HealthData>('/admin/v1/health', opts),
    login: (input, opts) =>
      request<LoginResult>('/admin/v1/auth/login', { ...opts, method: 'POST', body: input }),
    loginTotp: (input, opts) =>
      request<LoginResult>('/admin/v1/auth/login/totp', { ...opts, method: 'POST', body: input }),
    logout: (opts) =>
      request<Record<string, never>>('/admin/v1/auth/logout', {
        ...opts,
        method: 'POST',
        authenticated: true,
      }),
    me: (opts) => request<Principal>('/admin/v1/auth/me', { ...opts, authenticated: true }),
    getMySecurity: (opts) =>
      request<AdminSecurityStatus>('/admin/v1/auth/security', { ...opts, authenticated: true }),
    changeMyPassword: (input, opts) =>
      request<Record<string, never>>('/admin/v1/auth/password', {
        ...opts,
        method: 'POST',
        body: input,
        authenticated: true,
      }),
    setupMyTotp: (opts) =>
      request<TotpSetup>('/admin/v1/auth/security/totp/setup', {
        ...opts,
        method: 'POST',
        authenticated: true,
      }),
    enableMyTotp: (input, opts) =>
      request<AdminSecurityStatus>('/admin/v1/auth/security/totp/enable', {
        ...opts,
        method: 'POST',
        body: input,
        authenticated: true,
      }),
    disableMyTotp: (input, opts) =>
      request<AdminSecurityStatus>('/admin/v1/auth/security/totp/disable', {
        ...opts,
        method: 'POST',
        body: input,
        authenticated: true,
      }),
    listPermissions: (opts) =>
      request<{ items: Permission[] }>('/admin/v1/permissions', {
        ...opts,
        authenticated: true,
      }).then((d) => d.items),
    listAdmins: (query = {}, opts) =>
      request<AdminPage>(appendQuery('/admin/v1/admins', query), { ...opts, authenticated: true }),
    createAdmin: (input, opts) =>
      request<Admin>('/admin/v1/admins', {
        ...opts,
        method: 'POST',
        body: input,
        authenticated: true,
      }),
    updateAdmin: (id, input, opts) =>
      request<Admin>(`/admin/v1/admins/${id}`, {
        ...opts,
        method: 'PATCH',
        body: input,
        authenticated: true,
      }),
    deleteAdmin: (id, opts) =>
      request<Record<string, never>>(`/admin/v1/admins/${id}`, {
        ...opts,
        method: 'DELETE',
        authenticated: true,
      }),
    resetAdminPassword: (id, input, opts) =>
      request<Record<string, never>>(`/admin/v1/admins/${id}/reset-password`, {
        ...opts,
        method: 'POST',
        body: input,
        authenticated: true,
      }),
    resetAdminTotp: (id, opts) =>
      request<Record<string, never>>(`/admin/v1/admins/${id}/reset-totp`, {
        ...opts,
        method: 'POST',
        authenticated: true,
      }),
    unlockAdmin: (id, opts) =>
      request<Record<string, never>>(`/admin/v1/admins/${id}/unlock`, {
        ...opts,
        method: 'POST',
        authenticated: true,
      }),
    listAdminGroups: (opts) =>
      request<{ items: AdminGroup[] }>('/admin/v1/admin-groups', {
        ...opts,
        authenticated: true,
      }).then((d) => d.items),
    createAdminGroup: (input, opts) =>
      request<AdminGroup>('/admin/v1/admin-groups', {
        ...opts,
        method: 'POST',
        body: input,
        authenticated: true,
      }),
    updateAdminGroup: (id, input, opts) =>
      request<AdminGroup>(`/admin/v1/admin-groups/${id}`, {
        ...opts,
        method: 'PATCH',
        body: input,
        authenticated: true,
      }),
    deleteAdminGroup: (id, opts) =>
      request<Record<string, never>>(`/admin/v1/admin-groups/${id}`, {
        ...opts,
        method: 'DELETE',
        authenticated: true,
      }),
    listOperationLogs: (query = {}, opts) =>
      request<OperationLogPage>(appendQuery('/admin/v1/operation-logs', query), {
        ...opts,
        authenticated: true,
      }),
    getOperationLog: (id, opts) =>
      request<OperationLog>(`/admin/v1/operation-logs/${id}`, { ...opts, authenticated: true }),
    listLoginLogs: (query = {}, opts) =>
      request<LoginLogPage>(appendQuery('/admin/v1/login-logs', query), {
        ...opts,
        authenticated: true,
      }),
  };
}
