/**
 * 模块说明：Web 客户端 SDK 顶层契约类型定义，全部数据模型由 OpenAPI 生成产物推导。
 */
import type { SessionInvalidReason } from './core/error-codes';
import type { PlatformAdapter } from './platform/types';
import type { components } from './generated';

export type HealthResponse = components['schemas']['HealthResponse'];
export type HealthData = HealthResponse['data'];
export type UserAuthConfig = components['schemas']['UserAuthConfig'];
export type UserRegisterInput = components['schemas']['UserRegisterRequest'];
export type UserLoginInput = components['schemas']['UserLoginRequest'];
export type UserPhoneLoginInput = components['schemas']['UserPhoneLoginRequest'];
export type UserEmailLoginInput = components['schemas']['UserEmailLoginRequest'];
export type UserEmailBindInput = components['schemas']['UserEmailBindRequest'];
export type UserLoginData = components['schemas']['UserLoginData'];
export type SmsScene = components['schemas']['SmsScene'];
export type SmsSendInput = components['schemas']['SmsSendRequest'];
export type SmsSendData = components['schemas']['SmsSendData'];
export type EmailScene = components['schemas']['EmailScene'];
export type EmailSendInput = components['schemas']['EmailSendRequest'];
export type EmailSendData = components['schemas']['EmailSendData'];
export type SlideCaptchaChallengeData = components['schemas']['SlideCaptchaChallengeData'];
export type SlideCaptchaVerifyInput = components['schemas']['SlideCaptchaVerifyRequest'];
export type SlideCaptchaVerifyData = components['schemas']['SlideCaptchaVerifyData'];
export type UserRefreshTokenInput = components['schemas']['UserRefreshTokenRequest'];
export type UserTokenPair = components['schemas']['UserTokenPair'];
export type UserUpdateProfileInput = components['schemas']['UserUpdateProfileRequest'];
export type UserChangePasswordInput = components['schemas']['UserChangePasswordRequest'];
export type UserCancelSelfInput = components['schemas']['UserCancelSelfRequest'];
export type PublicUser = components['schemas']['PublicUser'];
export type DeviceOsType = components['schemas']['DeviceOsType'];
export type BatchSubRequest = components['schemas']['BatchSubRequest'];
export type BatchQueryInput = components['schemas']['BatchQueryRequest'];
export type BatchSubResult = components['schemas']['BatchSubResult'];
export type BatchQueryData = components['schemas']['BatchQueryData'];
export type SourceEventType = components['schemas']['SourceEventType'];
export type SourceEventReportInput = components['schemas']['SourceEventReportRequest'];
export type SourceEventReportData = components['schemas']['SourceEventReportData'];
export type CryptoMode = components['schemas']['CryptoMode'];
export type CryptoPublicKeyData = components['schemas']['CryptoPublicKeyData'];
export type CryptoRequestEnvelope = components['schemas']['CryptoRequestEnvelope'];
export type CryptoResponseData = components['schemas']['CryptoResponseData'];
export type OAuthProviderCode = components['schemas']['OAuthProviderCode'];
export type OAuthAppTypeCode = components['schemas']['OAuthAppTypeCode'];
export type OAuthWeChatMPScope = components['schemas']['OAuthWeChatMPScope'];
export type OAuthAuthorizeInput = components['schemas']['OAuthAuthorizeRequest'];
export type OAuthAuthorizeData = components['schemas']['OAuthAuthorizeData'];
export type OAuthCallbackInput = components['schemas']['OAuthCallbackRequest'];
export type OAuthMiniAppLoginInput = components['schemas']['OAuthMiniAppLoginRequest'];
export type OAuthUnbindInput = components['schemas']['OAuthUnbindRequest'];
export type UserOAuthBindingItem = components['schemas']['UserOAuthBindingItem'];
export type UserOAuthBindingListData = components['schemas']['UserOAuthBindingListData'];
export type StorageUploadSignInput = components['schemas']['StorageUploadSignRequest'];
export type StorageUploadSignData = components['schemas']['StorageUploadSignData'];
export type PlanType = components['schemas']['PlanType'];
export type PlanDurationUnit = components['schemas']['PlanDurationUnit'];
export type ClientPlanPaymentConfig = components['schemas']['ClientPlanPaymentConfig'];
export type MembershipPlanInfo = components['schemas']['MembershipPlanInfo'];
export type PointsPlanInfo = components['schemas']['PointsPlanInfo'];
export type ClientPlan = components['schemas']['ClientPlan'];
export type ClientPlanListData = components['schemas']['ClientPlanListData'];
export type ClientCoupon = components['schemas']['ClientCoupon'];
export type ClientCouponListData = components['schemas']['ClientCouponListData'];
export type ClientUserCoupon = components['schemas']['ClientUserCoupon'];
export type ClientUserCouponPage = components['schemas']['ClientUserCouponPage'];
export type ClientMembershipSummary = components['schemas']['ClientMembershipSummary'];
export type ClientMembershipGrant = components['schemas']['ClientMembershipGrant'];
export type ClientMembershipGrantPage = components['schemas']['ClientMembershipGrantPage'];
export type ClientOrderPreview = components['schemas']['ClientOrderPreview'];
export type ClientOrderView = components['schemas']['ClientOrderView'] & {
  payToken?: string;
  checkoutUrl?: string;
  channelTradeNo?: string;
};
export type ClientOrderPage = components['schemas']['ClientOrderPage'];
export type OrderCheckoutSummary = components['schemas']['OrderCheckoutSummary'];
export type OrderPayInitiateInput = components['schemas']['OrderPayInitiateRequest'];
export type OrderPayInitiateResult = components['schemas']['OrderPayInitiateResult'];
export type OrderPaySyncInput = components['schemas']['OrderPaySyncRequest'];

export interface PageQuery {
  page?: number;
  pageSize?: number;
}
export interface ListMyCouponsQuery extends PageQuery {
  status?: number;
}
export interface ClientOrderPreviewInput {
  planId: number;
  userCouponId?: number;
  customPriceCents?: number;
}
export interface ClientOrderCreateInput {
  planId: number;
  userCouponId?: number;
  customPriceCents?: number;
  bizOrderNo?: string;
  notifyUrl?: string;
  source?: string;
  clientRequestId?: string;
  params?: Record<string, unknown>;
}

/** 单产品 503 维护公告详情。 */
export type ClientPointSummary = components['schemas']['ClientPointSummary'];
export type ClientPointLogItem = components['schemas']['ClientPointLogItem'];
export type ClientPointLogPage = components['schemas']['ClientPointLogListEnvelope']['data'];
export interface ListMyPointLogsQuery extends PageQuery {
  year?: number;
  bizType?: number;
  direction?: number;
}

export interface MaintenanceBannerInfo {
  title: string;
  content: string;
  startAt?: string | null;
  endAt?: string | null;
}

/** 维护公告回调附带的产品上下文。 */
export interface MaintenanceBannerContext {
  productKey?: string;
}

/** 每次成功响应后透传给观测钩子的元信息（含服务端 requestId）。 */
export interface ResponseMeta {
  path: string;
  method: string;
  requestId: string;
  productKey?: string;
}

/** 单次接口调用的可选覆盖参数。 */
export interface RequestOptions {
  signal?: AbortSignal;
  productKey?: string;
}

/** 创建可移植 Web SDK 的初始化选项。 */
export interface CreateWebSdkOptions {
  baseUrl: string;
  /** 默认子产品标识（未配置 getProductKey 时生效，可通过 switchProduct 动态切换）。 */
  productKey?: string;
  /** 可选动态读取当前产品标识的回调（与 switchProduct 二选一）。 */
  getProductKey?: () => string | undefined;
  /** 平台适配器（浏览器、uni-app/小程序或内存测试适配器，默认自动使用浏览器适配器）。 */
  platform?: PlatformAdapter;
  /** 传输层自动加解密模式（auto 自动遵循服务端 /api/v1/crypto/public-key 策略，off 显式禁用）。 */
  encryption?: 'auto' | 'off';
  /** 自定义本地会话存储键前缀。 */
  sessionStoragePrefix?: string;
  /** 会话因被挤下线/吊销/过期失效时的统一回调。 */
  onSessionInvalid?: (reason: SessionInvalidReason, productKey: string, error: unknown) => void;
  /** 收到 503 SERVICE_MAINTENANCE 时的统一维护态回调。 */
  onMaintenance?: (info: MaintenanceBannerInfo, context?: MaintenanceBannerContext) => void;
  /** 每次成功响应后的元信息观测回调（含 requestId）。 */
  onResponse?: (meta: ResponseMeta) => void;
}
