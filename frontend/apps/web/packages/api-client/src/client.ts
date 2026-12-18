/**
 * 模块说明：用户端 Web 私有 API Client 工厂，仅暴露面向 C 端用户的受控 HTTP 接口。
 */
import { createPublicTransport } from './transport';
import type {
  BatchQueryInput,
  BatchQueryResponse,
  PublicClientOptions,
  PublicApiClient,
  HealthResponse,
  PublicUserResponse,
  SourceEventReportInput,
  SourceEventReportResponse,
  UserLoginInput,
  UserLoginResponse,
  UserRegisterInput,
} from './types';

/** 创建用户端只读 API 客户端实例，业务接口自动附带配置的 X-Product-Key。 */
export function createPublicClient(options: PublicClientOptions): PublicApiClient {
  const request = createPublicTransport(options);
  return Object.freeze({
    getHealth: (requestOptions = {}) => request<HealthResponse>('/api/v1/health', requestOptions),
    registerUser: (input: UserRegisterInput, requestOptions = {}) =>
      request<PublicUserResponse>('/api/v1/users', {
        ...requestOptions,
        method: 'POST',
        body: input,
        productScoped: true,
      }),
    loginUser: (input: UserLoginInput, requestOptions = {}) =>
      request<UserLoginResponse>('/api/v1/users/login', {
        ...requestOptions,
        method: 'POST',
        body: input,
        productScoped: true,
      }),
    getCurrentUser: (requestOptions = {}) =>
      request<PublicUserResponse>('/api/v1/users/me', {
        ...requestOptions,
        method: 'GET',
        productScoped: true,
      }),
    getUser: (id: number, requestOptions = {}) =>
      request<PublicUserResponse>(`/api/v1/users/${id}`, {
        ...requestOptions,
        method: 'GET',
        productScoped: true,
      }),
    reportEvent: (input: SourceEventReportInput, requestOptions = {}) =>
      request<SourceEventReportResponse>('/api/v1/events/report', {
        ...requestOptions,
        method: 'POST',
        body: input,
        productScoped: true,
      }),
    batchQuery: (input: BatchQueryInput, requestOptions = {}) =>
      request<BatchQueryResponse>('/api/v1/batch/query', {
        ...requestOptions,
        method: 'POST',
        body: input,
        productScoped: true,
      }),
  });
}
