/**
 * 模块说明：Admin SDK 产品子库用户全生命周期管理与产品认证设置模块。
 */
import type {
  AdminClient,
  ProductAuthSetting,
  ProductUser,
  ProductUserOperationLogPage,
  ProductUserPage,
  ProductUserSessionPage,
} from '../types';
import { appendQuery } from './query';
import type { AdminRequestFn } from './system';

export type AdminProductUserMethods = Pick<
  AdminClient,
  | 'listProductUsers'
  | 'createProductUser'
  | 'getProductUser'
  | 'updateProductUser'
  | 'resetProductUserPassword'
  | 'cancelProductUser'
  | 'listProductUserOperationLogs'
  | 'listProductUserSessions'
  | 'revokeProductUserSessions'
  | 'getProductAuthSetting'
  | 'updateProductAuthSetting'
>;

/** 构建管理端产品用户、操作日志、设备会话与认证设置接口集。 */
export function createAdminProductUserModule(request: AdminRequestFn): AdminProductUserMethods {
  return {
    listProductUsers: (query = {}, opts) =>
      request<ProductUserPage>(appendQuery('/admin/v1/product-users', query), {
        ...opts,
        authenticated: true,
        productScoped: true,
      }),
    createProductUser: (input, opts) =>
      request<ProductUser>('/admin/v1/product-users', {
        ...opts,
        method: 'POST',
        body: input,
        authenticated: true,
        productScoped: true,
      }),
    getProductUser: (id, opts) =>
      request<ProductUser>(`/admin/v1/product-users/${id}`, {
        ...opts,
        authenticated: true,
        productScoped: true,
      }),
    updateProductUser: (id, input, opts) =>
      request<ProductUser>(`/admin/v1/product-users/${id}`, {
        ...opts,
        method: 'PATCH',
        body: input,
        authenticated: true,
        productScoped: true,
      }),
    resetProductUserPassword: (id, input, opts) =>
      request<Record<string, never>>(`/admin/v1/product-users/${id}/reset-password`, {
        ...opts,
        method: 'POST',
        body: input,
        authenticated: true,
        productScoped: true,
      }),
    cancelProductUser: (id, input = {}, opts) =>
      request<ProductUser>(`/admin/v1/product-users/${id}/cancel`, {
        ...opts,
        method: 'POST',
        body: input,
        authenticated: true,
        productScoped: true,
      }),
    listProductUserOperationLogs: (id, query = {}, opts) =>
      request<ProductUserOperationLogPage>(
        appendQuery(`/admin/v1/product-users/${id}/operation-logs`, query),
        { ...opts, authenticated: true, productScoped: true },
      ),
    listProductUserSessions: (id, query = {}, opts) =>
      request<ProductUserSessionPage>(
        appendQuery(`/admin/v1/product-users/${id}/sessions`, query),
        {
          ...opts,
          authenticated: true,
          productScoped: true,
        },
      ),
    revokeProductUserSessions: (id, input = {}, opts) =>
      request<Record<string, never>>(`/admin/v1/product-users/${id}/sessions/revoke`, {
        ...opts,
        method: 'POST',
        body: input,
        authenticated: true,
        productScoped: true,
      }),
    getProductAuthSetting: (opts) =>
      request<ProductAuthSetting>('/admin/v1/product-settings/auth', {
        ...opts,
        authenticated: true,
        productScoped: true,
      }),
    updateProductAuthSetting: (input, opts) =>
      request<ProductAuthSetting>('/admin/v1/product-settings/auth', {
        ...opts,
        method: 'PATCH',
        body: input,
        authenticated: true,
        productScoped: true,
      }),
  };
}
