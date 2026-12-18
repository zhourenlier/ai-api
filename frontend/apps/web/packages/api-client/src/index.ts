/**
 * 模块说明：用户端 Web 私有 API Client 统一出口，导出客户端工厂、错误类及契约模型。
 */
export { ApiError } from './errors';
export type { ApiErrorKind, ApiErrorOptions } from './errors';
export type {
  HealthResponse,
  HealthData,
  UserRegisterInput,
  UserLoginInput,
  UserLoginData,
  UserLoginResponse,
  PublicUserResponse,
  PublicUser,
  DeviceOsType,
  SourceEventType,
  SourceEventReportInput,
  SourceEventReportData,
  SourceEventReportResponse,
  MaintenanceBannerInfo,
  PublicClientOptions,
  PublicRequestOptions,
  PublicApiClient,
} from './types';
export { createPublicClient } from './client';
