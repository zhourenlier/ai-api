/**
 * 模块说明：管理端私有 API Client 第三方登录子模块，覆盖开放平台主体、全局应用账号池与产品级选用配置。
 */
import type {
  AdminClient,
  OAuthApp,
  OAuthAppOptions,
  OAuthSubject,
  ProductOAuthSetting,
} from '../types';
import type { AdminRequestFn } from './system';

export type AdminOAuthMethods = Pick<
  AdminClient,
  | 'listOAuthSubjects'
  | 'createOAuthSubject'
  | 'updateOAuthSubject'
  | 'deleteOAuthSubject'
  | 'listOAuthApps'
  | 'listOAuthAppOptions'
  | 'createOAuthApp'
  | 'updateOAuthApp'
  | 'deleteOAuthApp'
  | 'getProductOAuthSetting'
  | 'updateProductOAuthSetting'
>;

/** 构建可选查询参数字符串，忽略空值字段。 */
function buildQuery(params?: Record<string, string | number | undefined>): string {
  if (!params) return '';
  const search = new URLSearchParams();
  for (const [key, value] of Object.entries(params)) {
    if (value !== undefined && value !== '') {
      search.set(key, String(value));
    }
  }
  const encoded = search.toString();
  return encoded ? `?${encoded}` : '';
}

/** 创建管理端第三方登录主体、账号池与产品选用接口模块。 */
export function createAdminOAuthModule(request: AdminRequestFn): AdminOAuthMethods {
  return {
    listOAuthSubjects: async (query, options) => {
      const data = await request<{ items: OAuthSubject[] }>(
        `/admin/v1/oauth-subjects${buildQuery(query)}`,
        { ...options, authenticated: true, method: 'GET' },
      );
      return data.items;
    },
    createOAuthSubject: (input, options) =>
      request<OAuthSubject>('/admin/v1/oauth-subjects', {
        ...options,
        authenticated: true,
        body: input,
        method: 'POST',
      }),
    updateOAuthSubject: (id, input, options) =>
      request<OAuthSubject>(`/admin/v1/oauth-subjects/${id}`, {
        ...options,
        authenticated: true,
        body: input,
        method: 'PATCH',
      }),
    deleteOAuthSubject: (id, options) =>
      request<Record<string, never>>(`/admin/v1/oauth-subjects/${id}`, {
        ...options,
        authenticated: true,
        method: 'DELETE',
      }),
    listOAuthApps: async (query, options) => {
      const data = await request<{ items: OAuthApp[] }>(
        `/admin/v1/oauth-apps${buildQuery(query)}`,
        { ...options, authenticated: true, method: 'GET' },
      );
      return data.items;
    },
    listOAuthAppOptions: (options) =>
      request<OAuthAppOptions>('/admin/v1/oauth-apps/options', {
        ...options,
        authenticated: true,
        method: 'GET',
      }),
    createOAuthApp: (input, options) =>
      request<OAuthApp>('/admin/v1/oauth-apps', {
        ...options,
        authenticated: true,
        body: input,
        method: 'POST',
      }),
    updateOAuthApp: (id, input, options) =>
      request<OAuthApp>(`/admin/v1/oauth-apps/${id}`, {
        ...options,
        authenticated: true,
        body: input,
        method: 'PATCH',
      }),
    deleteOAuthApp: (id, options) =>
      request<Record<string, never>>(`/admin/v1/oauth-apps/${id}`, {
        ...options,
        authenticated: true,
        method: 'DELETE',
      }),
    getProductOAuthSetting: (options) =>
      request<ProductOAuthSetting>('/admin/v1/product-settings/oauth', {
        ...options,
        authenticated: true,
        productScoped: true,
        method: 'GET',
      }),
    updateProductOAuthSetting: (input, options) =>
      request<ProductOAuthSetting>('/admin/v1/product-settings/oauth', {
        ...options,
        authenticated: true,
        productScoped: true,
        body: input,
        method: 'PATCH',
      }),
  };
}
