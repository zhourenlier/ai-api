/**
 * 模块说明：用户端 Web 私有 API Client 类型定义，所有契约类型均由 OpenAPI 生成产物推导。
 */
import type { components } from './generated';

export type HealthResponse = components['schemas']['HealthResponse'];
export type HealthData = HealthResponse['data'];
export type UserRegisterInput = components['schemas']['UserRegisterRequest'];
export type UserLoginInput = components['schemas']['UserLoginRequest'];
export type UserLoginData = components['schemas']['UserLoginData'];
export type UserLoginResponse = components['schemas']['UserLoginEnvelope'];
export type PublicUserResponse = components['schemas']['PublicUserEnvelope'];
export type PublicUser = components['schemas']['PublicUser'];
export type DeviceOsType = components['schemas']['DeviceOsType'];
export type BatchSubRequest = components['schemas']['BatchSubRequest'];
export type BatchQueryInput = components['schemas']['BatchQueryRequest'];
export type BatchSubResult = components['schemas']['BatchSubResult'];
export type BatchQueryResponse = components['schemas']['BatchQueryEnvelope'];
export type BatchQueryData = components['schemas']['BatchQueryData'];
export type SourceEventType = components['schemas']['SourceEventType'];
export type SourceEventReportInput = components['schemas']['SourceEventReportRequest'];
export type SourceEventReportData = components['schemas']['SourceEventReportData'];
export type SourceEventReportResponse = components['schemas']['SourceEventReportEnvelope'];

export interface MaintenanceBannerInfo {
  title: string;
  content: string;
  startAt?: string | null;
  endAt?: string | null;
}

export interface MaintenanceBannerContext {
  productKey?: string;
}

export interface PublicClientOptions {
  baseUrl: string;
  productKey?: string;
  getProductKey?: () => string | undefined;
  getDeviceCode?: () => string | undefined;
  getDeviceOs?: () => string | undefined;
  getAccessToken?: () => string | undefined;
  onMaintenance?: (info: MaintenanceBannerInfo, context?: MaintenanceBannerContext) => void;
  fetcher?: typeof fetch;
  createRequestId?: () => string;
}

export interface PublicRequestOptions {
  signal?: AbortSignal;
  method?: 'GET' | 'POST';
  body?: unknown;
  productScoped?: boolean;
  productKey?: string;
}

export interface PublicApiClient {
  getHealth(options?: PublicRequestOptions): Promise<HealthResponse>;
  registerUser(
    input: UserRegisterInput,
    options?: PublicRequestOptions,
  ): Promise<PublicUserResponse>;
  loginUser(input: UserLoginInput, options?: PublicRequestOptions): Promise<UserLoginResponse>;
  getCurrentUser(options?: PublicRequestOptions): Promise<PublicUserResponse>;
  getUser(id: number, options?: PublicRequestOptions): Promise<PublicUserResponse>;
  reportEvent(
    input: SourceEventReportInput,
    options?: PublicRequestOptions,
  ): Promise<SourceEventReportResponse>;
  batchQuery(input: BatchQueryInput, options?: PublicRequestOptions): Promise<BatchQueryResponse>;
}
