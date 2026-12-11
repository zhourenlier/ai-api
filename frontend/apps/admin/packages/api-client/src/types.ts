import type { ApiError } from './errors';
import type { components, operations } from './generated';

export type Principal = components['schemas']['Principal'];
export type Admin = components['schemas']['Admin'];
export type AdminGroup = components['schemas']['AdminGroup'];
export type GroupReference = components['schemas']['GroupReference'];
export type Permission = components['schemas']['Permission'];
export type OperationLog = components['schemas']['OperationLog'];
export type LoginLog = components['schemas']['LoginLog'];
export type AdminStatus = components['schemas']['AdminStatus'];
export type HealthData = components['schemas']['HealthData'];
export type LoginInput = operations['loginAdmin']['requestBody']['content']['application/json'];
export type LoginResult = components['schemas']['LoginResponse']['data'];
export type AdminCreateInput = components['schemas']['AdminCreateRequest'];
export type AdminUpdateInput = components['schemas']['AdminUpdateRequest'];
export type AdminGroupInput = components['schemas']['AdminGroupRequest'];
export type ResetPasswordInput = components['schemas']['ResetPasswordRequest'];
export type AdminPage = components['schemas']['AdminPage'];
export type OperationLogPage = components['schemas']['OperationLogPage'];
export type LoginLogPage = components['schemas']['LoginLogPage'];
export type ListAdminsQuery = NonNullable<operations['listAdmins']['parameters']['query']>;
export type ListOperationLogsQuery = NonNullable<
  operations['listAdminOperationLogs']['parameters']['query']
>;
export type ListLoginLogsQuery = NonNullable<
  operations['listAdminLoginLogs']['parameters']['query']
>;

export type Envelope<T> = components['schemas']['BaseEnvelope'] & { data: T };

export interface RequestOptions {
  signal?: AbortSignal;
}

export interface ClientRequestOptions extends RequestOptions {
  authenticated?: boolean;
  body?: unknown;
  method?: 'DELETE' | 'GET' | 'PATCH' | 'POST';
}

export interface CreateAdminClientOptions {
  baseUrl: string;
  getAccessToken?: () => string | undefined;
  onUnauthorized?: (error: ApiError) => void;
  createRequestId?: () => string;
  fetch?: typeof globalThis.fetch;
}

export interface AdminClient {
  getHealth(options?: RequestOptions): Promise<HealthData>;
  login(input: LoginInput, options?: RequestOptions): Promise<LoginResult>;
  logout(options?: RequestOptions): Promise<Record<string, never>>;
  me(options?: RequestOptions): Promise<Principal>;
  listPermissions(options?: RequestOptions): Promise<Permission[]>;
  listAdmins(query?: ListAdminsQuery, options?: RequestOptions): Promise<AdminPage>;
  createAdmin(input: AdminCreateInput, options?: RequestOptions): Promise<Admin>;
  updateAdmin(id: number, input: AdminUpdateInput, options?: RequestOptions): Promise<Admin>;
  deleteAdmin(id: number, options?: RequestOptions): Promise<Record<string, never>>;
  resetAdminPassword(
    id: number,
    input: ResetPasswordInput,
    options?: RequestOptions,
  ): Promise<Record<string, never>>;
  listAdminGroups(options?: RequestOptions): Promise<AdminGroup[]>;
  createAdminGroup(input: AdminGroupInput, options?: RequestOptions): Promise<AdminGroup>;
  updateAdminGroup(
    id: number,
    input: AdminGroupInput,
    options?: RequestOptions,
  ): Promise<AdminGroup>;
  deleteAdminGroup(id: number, options?: RequestOptions): Promise<Record<string, never>>;
  listOperationLogs(
    query?: ListOperationLogsQuery,
    options?: RequestOptions,
  ): Promise<OperationLogPage>;
  getOperationLog(id: number, options?: RequestOptions): Promise<OperationLog>;
  listLoginLogs(query?: ListLoginLogsQuery, options?: RequestOptions): Promise<LoginLogPage>;
}
