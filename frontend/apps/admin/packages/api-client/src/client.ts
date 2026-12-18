/**
 * 模块说明：管理端私有 API Client 工厂，集中封装全部受控管理端 HTTP 接口调用。
 */
import { createAdminTransport } from './transport';
import type {
  CreateAdminClientOptions,
  AdminClient,
  HealthData,
  LoginResult,
  Principal,
  Permission,
  AdminPage,
  Admin,
  AdminGroup,
  OperationLogPage,
  OperationLog,
  LoginLogPage,
  ProductPage,
  ProductOption,
  Product,
  MaintenanceNoticePage,
  MaintenanceNotice,
  ProductUserPage,
  ProductUser,
  Source,
  SourcePage,
  SourceDailyStatItem,
  SourceEventLogPage,
  BatchQueryData,
} from './types';

/** 将查询对象序列化为 URL 查询参数，过滤空值与未定义字段。 */
function appendQuery(path: string, query: object) {
  const search = new URLSearchParams();
  for (const [key, value] of Object.entries(query)) {
    if ((typeof value === 'string' || typeof value === 'number') && value !== '') {
      search.set(key, String(value));
    }
  }
  const serialized = search.toString();
  return serialized ? `${path}?${serialized}` : path;
}

/** 创建管理端强类型 API 客户端实例，支持自动注入 Bearer Token 与产品上下文 X-Product-Key。 */
export function createAdminClient(options: CreateAdminClientOptions): AdminClient {
  const request = createAdminTransport(options);
  return {
    getHealth: (requestOptions) => request<HealthData>('/admin/v1/health', requestOptions),
    login: (input, requestOptions) =>
      request<LoginResult>('/admin/v1/auth/login', {
        ...requestOptions,
        method: 'POST',
        body: input,
      }),
    logout: (requestOptions) =>
      request<Record<string, never>>('/admin/v1/auth/logout', {
        ...requestOptions,
        method: 'POST',
        authenticated: true,
      }),
    me: (requestOptions) =>
      request<Principal>('/admin/v1/auth/me', { ...requestOptions, authenticated: true }),
    listPermissions: (requestOptions) =>
      request<{ items: Permission[] }>('/admin/v1/permissions', {
        ...requestOptions,
        authenticated: true,
      }).then((data) => data.items),
    listAdmins: (query = {}, requestOptions) =>
      request<AdminPage>(appendQuery('/admin/v1/admins', query), {
        ...requestOptions,
        authenticated: true,
      }),
    createAdmin: (input, requestOptions) =>
      request<Admin>('/admin/v1/admins', {
        ...requestOptions,
        method: 'POST',
        body: input,
        authenticated: true,
      }),
    updateAdmin: (id, input, requestOptions) =>
      request<Admin>(`/admin/v1/admins/${id}`, {
        ...requestOptions,
        method: 'PATCH',
        body: input,
        authenticated: true,
      }),
    deleteAdmin: (id, requestOptions) =>
      request<Record<string, never>>(`/admin/v1/admins/${id}`, {
        ...requestOptions,
        method: 'DELETE',
        authenticated: true,
      }),
    resetAdminPassword: (id, input, requestOptions) =>
      request<Record<string, never>>(`/admin/v1/admins/${id}/reset-password`, {
        ...requestOptions,
        method: 'POST',
        body: input,
        authenticated: true,
      }),
    listAdminGroups: (requestOptions) =>
      request<{ items: AdminGroup[] }>('/admin/v1/admin-groups', {
        ...requestOptions,
        authenticated: true,
      }).then((data) => data.items),
    createAdminGroup: (input, requestOptions) =>
      request<AdminGroup>('/admin/v1/admin-groups', {
        ...requestOptions,
        method: 'POST',
        body: input,
        authenticated: true,
      }),
    updateAdminGroup: (id, input, requestOptions) =>
      request<AdminGroup>(`/admin/v1/admin-groups/${id}`, {
        ...requestOptions,
        method: 'PATCH',
        body: input,
        authenticated: true,
      }),
    deleteAdminGroup: (id, requestOptions) =>
      request<Record<string, never>>(`/admin/v1/admin-groups/${id}`, {
        ...requestOptions,
        method: 'DELETE',
        authenticated: true,
      }),
    listOperationLogs: (query = {}, requestOptions) =>
      request<OperationLogPage>(appendQuery('/admin/v1/operation-logs', query), {
        ...requestOptions,
        authenticated: true,
      }),
    getOperationLog: (id, requestOptions) =>
      request<OperationLog>(`/admin/v1/operation-logs/${id}`, {
        ...requestOptions,
        authenticated: true,
      }),
    listLoginLogs: (query = {}, requestOptions) =>
      request<LoginLogPage>(appendQuery('/admin/v1/login-logs', query), {
        ...requestOptions,
        authenticated: true,
      }),
    listProducts: (query = {}, requestOptions) =>
      request<ProductPage>(appendQuery('/admin/v1/products', query), {
        ...requestOptions,
        authenticated: true,
      }),
    listProductOptions: (requestOptions) =>
      request<{ items: ProductOption[] }>('/admin/v1/products/options', {
        ...requestOptions,
        authenticated: true,
      }).then((data) => data.items),
    getProduct: (id, requestOptions) =>
      request<Product>(`/admin/v1/products/${id}`, {
        ...requestOptions,
        authenticated: true,
      }),
    createProduct: (input, requestOptions) =>
      request<Product>('/admin/v1/products', {
        ...requestOptions,
        method: 'POST',
        body: input,
        authenticated: true,
      }),
    updateProduct: (id, input, requestOptions) =>
      request<Product>(`/admin/v1/products/${id}`, {
        ...requestOptions,
        method: 'PATCH',
        body: input,
        authenticated: true,
      }),
    provisionProduct: (id, requestOptions) =>
      request<Product>(`/admin/v1/products/${id}/provision`, {
        ...requestOptions,
        method: 'POST',
        authenticated: true,
      }),
    listMaintenanceNotices: (query = {}, requestOptions) =>
      request<MaintenanceNoticePage>(appendQuery('/admin/v1/maintenance-notices', query), {
        ...requestOptions,
        authenticated: true,
      }),
    createMaintenanceNotice: (input, requestOptions) =>
      request<MaintenanceNotice>('/admin/v1/maintenance-notices', {
        ...requestOptions,
        method: 'POST',
        body: input,
        authenticated: true,
      }),
    updateMaintenanceNotice: (id, input, requestOptions) =>
      request<MaintenanceNotice>(`/admin/v1/maintenance-notices/${id}`, {
        ...requestOptions,
        method: 'PATCH',
        body: input,
        authenticated: true,
      }),
    deleteMaintenanceNotice: (id, requestOptions) =>
      request<Record<string, never>>(`/admin/v1/maintenance-notices/${id}`, {
        ...requestOptions,
        method: 'DELETE',
        authenticated: true,
      }),
    listProductUsers: (query = {}, requestOptions) =>
      request<ProductUserPage>(appendQuery('/admin/v1/product-users', query), {
        ...requestOptions,
        authenticated: true,
        productScoped: true,
      }),
    getProductUser: (id, requestOptions) =>
      request<ProductUser>(`/admin/v1/product-users/${id}`, {
        ...requestOptions,
        authenticated: true,
        productScoped: true,
      }),
    updateProductUser: (id, input, requestOptions) =>
      request<ProductUser>(`/admin/v1/product-users/${id}`, {
        ...requestOptions,
        method: 'PATCH',
        body: input,
        authenticated: true,
        productScoped: true,
      }),
    listSources: (query = {}, requestOptions) =>
      request<SourcePage>(appendQuery('/admin/v1/sources', query), {
        ...requestOptions,
        authenticated: true,
        productScoped: true,
      }),
    createSource: (input, requestOptions) =>
      request<Source>('/admin/v1/sources', {
        ...requestOptions,
        method: 'POST',
        body: input,
        authenticated: true,
        productScoped: true,
      }),
    deleteSource: (id, requestOptions) =>
      request<Record<string, never>>(`/admin/v1/sources/${id}`, {
        ...requestOptions,
        method: 'DELETE',
        authenticated: true,
        productScoped: true,
      }),
    listSourceDailyStats: (query = {}, requestOptions) =>
      request<{ items: SourceDailyStatItem[] }>(
        appendQuery('/admin/v1/source-stats/daily', query),
        {
          ...requestOptions,
          authenticated: true,
          productScoped: true,
        },
      ).then((data) => data.items),
    listSourceEventLogs: (query = {}, requestOptions) =>
      request<SourceEventLogPage>(appendQuery('/admin/v1/source-events', query), {
        ...requestOptions,
        authenticated: true,
        productScoped: true,
      }),
    batchQuery: (input, requestOptions) =>
      request<BatchQueryData>('/admin/v1/batch/query', {
        ...requestOptions,
        method: 'POST',
        body: input,
        authenticated: true,
      }),
  };
}
