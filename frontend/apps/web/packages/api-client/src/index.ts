/**
 * 模块说明：用户端 Web 私有可移植 SDK 统一出口，导出 createWebSdk、平台适配器、错误码、枚举与全部强类型模型。
 */
export { createWebSdk } from './client';
export type { WebSdk } from './client';
export { ApiError, isApiError } from './core/errors';
export type { ApiErrorKind, ApiErrorOptions } from './core/errors';
export {
  WebErrorCode,
  SESSION_INVALID_ERROR_CODES,
  mapSessionInvalidReason,
} from './core/error-codes';
export type { WebErrorCodeValue, SessionInvalidReason } from './core/error-codes';
export { createBrowserPlatform } from './platform/browser';
export type { BrowserPlatformOptions } from './platform/browser';
export { createMemoryPlatform } from './platform/memory';
export type { MemoryPlatformOptions } from './platform/memory';
export type {
  CryptoAdapter,
  DeviceProvider,
  HttpClient,
  HttpRequest,
  HttpResponse,
  LockAdapter,
  PlatformAdapter,
  StorageAdapter,
} from './platform/types';
export { SessionManager } from './session/session-manager';
export type { SessionChangeListener, SessionInvalidListener } from './session/session-manager';
export type { StoredSession } from './session/token-store';
export type { AuthModule } from './modules/auth';
export type { OAuthModule } from './modules/oauth';
export type { CaptchaModule } from './modules/captcha';
export type { UserModule } from './modules/user';
export type { StorageModule } from './modules/storage';
export type { EventModule } from './modules/event';
export type { PlanModule } from './modules/plan';
export type { CouponModule } from './modules/coupon';
export type { MembershipModule } from './modules/membership';
export type { PointModule } from './modules/point';
export type { OrderModule } from './modules/order';
export type { SystemModule } from './modules/system';
export {
  USER_STATUS,
  DEVICE_OS,
  SOURCE_EVENT,
  SOURCE_EVENT_OPTIONS,
  PLAN_TYPE,
  PLAN_TYPE_LABELS,
  PLAN_DURATION_UNIT,
  formatDeviceOs,
} from './enums';
export type {
  HealthResponse,
  HealthData,
  UserAuthConfig,
  UserRegisterInput,
  UserLoginInput,
  UserPhoneLoginInput,
  UserEmailLoginInput,
  UserEmailBindInput,
  UserLoginData,
  SmsScene,
  SmsSendInput,
  SmsSendData,
  EmailScene,
  EmailSendInput,
  EmailSendData,
  SlideCaptchaChallengeData,
  SlideCaptchaVerifyInput,
  SlideCaptchaVerifyData,
  UserRefreshTokenInput,
  UserTokenPair,
  UserUpdateProfileInput,
  UserChangePasswordInput,
  UserCancelSelfInput,
  PublicUser,
  DeviceOsType,
  BatchSubRequest,
  BatchQueryInput,
  BatchSubResult,
  BatchQueryData,
  SourceEventType,
  SourceEventReportInput,
  SourceEventReportData,
  CryptoMode,
  CryptoPublicKeyData,
  CryptoRequestEnvelope,
  CryptoResponseData,
  OAuthProviderCode,
  OAuthAppTypeCode,
  OAuthWeChatMPScope,
  OAuthAuthorizeInput,
  OAuthAuthorizeData,
  OAuthCallbackInput,
  OAuthMiniAppLoginInput,
  OAuthUnbindInput,
  UserOAuthBindingItem,
  UserOAuthBindingListData,
  StorageUploadSignInput,
  StorageUploadSignData,
  PlanType,
  PlanDurationUnit,
  ClientPlanPaymentConfig,
  MembershipPlanInfo,
  PointsPlanInfo,
  ClientPlan,
  ClientPlanListData,
  ClientCoupon,
  ClientCouponListData,
  ClientUserCoupon,
  ClientUserCouponPage,
  ClientMembershipSummary,
  ClientMembershipGrant,
  ClientMembershipGrantPage,
  ClientPointSummary,
  ClientPointLogItem,
  ClientPointLogPage,
  ListMyPointLogsQuery,
  ClientOrderPreview,
  ClientOrderView,
  ClientOrderPage,
  PageQuery,
  ListMyCouponsQuery,
  ClientOrderPreviewInput,
  ClientOrderCreateInput,
  MaintenanceBannerInfo,
  MaintenanceBannerContext,
  ResponseMeta,
  RequestOptions,
  CreateWebSdkOptions,
} from './types';
