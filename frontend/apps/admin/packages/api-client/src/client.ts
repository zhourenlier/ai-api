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
} from './types';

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
  };
}
