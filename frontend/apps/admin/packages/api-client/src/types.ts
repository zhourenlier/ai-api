/**
 * 模块说明：管理端私有 API Client 类型定义，全部实体与分页类型均由 OpenAPI 生成产物推导。
 */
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
export type Product = components['schemas']['Product'];
export type ProductOption = components['schemas']['ProductOption'];
export type ProductStatus = components['schemas']['ProductStatus'];
export type ProductPage = components['schemas']['ProductPage'];
export type ProductCreateInput = components['schemas']['ProductCreateRequest'];
export type ProductUpdateInput = components['schemas']['ProductUpdateRequest'];
export type MaintenanceNotice = components['schemas']['MaintenanceNotice'];
export type MaintenanceStatus = components['schemas']['MaintenanceStatus'];
export type MaintenanceNoticePage = components['schemas']['MaintenanceNoticePage'];
export type MaintenanceNoticeCreateInput = components['schemas']['MaintenanceNoticeCreateRequest'];
export type MaintenanceNoticeUpdateInput = components['schemas']['MaintenanceNoticeUpdateRequest'];
export type ProductUser = components['schemas']['ProductUser'];
export type ProductUserStatus = components['schemas']['ProductUserStatus'];
export type ProductUserPage = components['schemas']['ProductUserPage'];
export type ProductUserCreateInput = components['schemas']['ProductUserCreateRequest'];
export type ProductUserUpdateInput = components['schemas']['ProductUserUpdateRequest'];
export type ProductUserResetPasswordInput =
  components['schemas']['ProductUserResetPasswordRequest'];
export type ProductUserCancelInput = components['schemas']['ProductUserCancelRequest'];
export type ProductUserRevokeSessionsInput =
  components['schemas']['ProductUserRevokeSessionsRequest'];
export type ProductUserOperationLog = components['schemas']['ProductUserOperationLog'];
export type ProductUserOperationLogPage = components['schemas']['ProductUserOperationLogPage'];
export type ProductUserSession = components['schemas']['ProductUserSession'];
export type ProductUserSessionPage = components['schemas']['ProductUserSessionPage'];
export type ProductAuthSetting = components['schemas']['ProductAuthSetting'];
export type ProductAuthSettingUpdateInput =
  components['schemas']['ProductAuthSettingUpdateRequest'];
export type BatchSubRequest = components['schemas']['BatchSubRequest'];
export type BatchQueryInput = components['schemas']['BatchQueryRequest'];
export type BatchSubResult = components['schemas']['BatchSubResult'];
export type BatchQueryData = components['schemas']['BatchQueryData'];
export type SourceEventType = components['schemas']['SourceEventType'];
export type DeviceOsType = components['schemas']['DeviceOsType'];
export type Source = components['schemas']['Source'];
export type SourceCreateInput = components['schemas']['SourceCreateRequest'];
export type SourcePage = components['schemas']['SourcePage'];
export type SourceDailyStatItem = components['schemas']['SourceDailyStatItem'];
export type SourceEventLogItem = components['schemas']['SourceEventLogItem'];
export type SourceEventLogPage = components['schemas']['SourceEventLogPage'];
export type CryptoMode = components['schemas']['CryptoMode'];
export type CryptoRequestEnvelope = components['schemas']['CryptoRequestEnvelope'];
export type CryptoResponseData = components['schemas']['CryptoResponseData'];
export type AdminCryptoEncryptInput = components['schemas']['AdminCryptoEncryptRequest'];
export type AdminCryptoEncryptResult = components['schemas']['AdminCryptoEncryptData'];
export type AdminCryptoDecryptInput = components['schemas']['AdminCryptoDecryptRequest'];
export type AdminCryptoDecryptResult = components['schemas']['AdminCryptoDecryptData'];
export type OAuthProviderInt = components['schemas']['OAuthProviderInt'];
export type OAuthProviderCode = components['schemas']['OAuthProviderCode'];
export type OAuthAppTypeInt = components['schemas']['OAuthAppTypeInt'];
export type OAuthAppTypeCode = components['schemas']['OAuthAppTypeCode'];
export type OAuthStatus = components['schemas']['OAuthStatus'];
export type OAuthWeChatMPScope = components['schemas']['OAuthWeChatMPScope'];
export type OAuthSubject = components['schemas']['OAuthSubject'];
export type OAuthSubjectCreateInput = components['schemas']['OAuthSubjectCreateRequest'];
export type OAuthSubjectUpdateInput = components['schemas']['OAuthSubjectUpdateRequest'];
export type OAuthAppConfigView = components['schemas']['OAuthAppConfigView'];
export type OAuthAppConfigInput = components['schemas']['OAuthAppConfigInput'];
export type OAuthApp = components['schemas']['OAuthApp'];
export type OAuthAppCreateInput = components['schemas']['OAuthAppCreateRequest'];
export type OAuthAppUpdateInput = components['schemas']['OAuthAppUpdateRequest'];
export type OAuthAppOptions = components['schemas']['OAuthAppOptionListData'];
export type ProductOAuthAppItem = components['schemas']['ProductOAuthAppItem'];
export type ProductOAuthSetting = components['schemas']['ProductOAuthSetting'];
export type ProductOAuthAppBindingInput = components['schemas']['ProductOAuthAppBindingInput'];
export type ProductOAuthSettingUpdateInput =
  components['schemas']['ProductOAuthSettingUpdateRequest'];
export type ListOAuthSubjectsQuery = NonNullable<
  operations['listAdminOAuthSubjects']['parameters']['query']
>;
export type ListOAuthAppsQuery = NonNullable<
  operations['listAdminOAuthApps']['parameters']['query']
>;

export type LoginInput = operations['loginAdmin']['requestBody']['content']['application/json'];
export type LoginResult = components['schemas']['LoginResponse']['data'];
export type LoginTotpInput = components['schemas']['LoginTotpRequest'];
export type ChangeMyPasswordInput = components['schemas']['ChangeMyPasswordRequest'];
export type AdminSecurityStatus = components['schemas']['AdminSecurityStatus'];
export type TotpSetup = components['schemas']['TotpSetup'];
export type EnableTotpInput = components['schemas']['EnableTotpRequest'];
export type DisableTotpInput = components['schemas']['DisableTotpRequest'];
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
export type ListProductsQuery = NonNullable<operations['listAdminProducts']['parameters']['query']>;
export type ListMaintenanceNoticesQuery = NonNullable<
  operations['listAdminMaintenanceNotices']['parameters']['query']
>;
export type ListProductUsersQuery = NonNullable<
  operations['listAdminProductUsers']['parameters']['query']
>;
export type ListProductUserOperationLogsQuery = NonNullable<
  operations['listAdminProductUserOperationLogs']['parameters']['query']
>;
export type ListProductUserSessionsQuery = NonNullable<
  operations['listAdminProductUserSessions']['parameters']['query']
>;
export type ListSourcesQuery = NonNullable<operations['listAdminSources']['parameters']['query']>;
export type ListSourceDailyStatsQuery = NonNullable<
  operations['listAdminSourceDailyStats']['parameters']['query']
>;
export type ListSourceEventLogsQuery = NonNullable<
  operations['listAdminSourceEventLogs']['parameters']['query']
>;
export type PlanType = components['schemas']['PlanType'];
export type PlanStatus = components['schemas']['PlanStatus'];
export type PlanDurationUnit = components['schemas']['PlanDurationUnit'];
export type AdminPlanPaymentConfig = components['schemas']['AdminPlanPaymentConfig'];
export type MembershipPlanInfo = components['schemas']['MembershipPlanInfo'];
export type PointsPlanInfo = components['schemas']['PointsPlanInfo'];
export type AdminMembershipPlan = components['schemas']['AdminMembershipPlan'];
export type AdminMembershipPlanPage = components['schemas']['AdminMembershipPlanListData'];
export type AdminMembershipPlanCreateInput =
  components['schemas']['AdminMembershipPlanCreateRequest'];
export type AdminMembershipPlanUpdateInput =
  components['schemas']['AdminMembershipPlanUpdateRequest'];
export type AdminPointsPlan = components['schemas']['AdminPointsPlan'];
export type AdminPointsPlanPage = components['schemas']['AdminPointsPlanListData'];
export type AdminPointsPlanCreateInput = components['schemas']['AdminPointsPlanCreateRequest'];
export type AdminPointsPlanUpdateInput = components['schemas']['AdminPointsPlanUpdateRequest'];
export type ListMembershipPlansQuery = NonNullable<
  operations['listAdminMembershipPlans']['parameters']['query']
>;
export type ListPointsPlansQuery = NonNullable<
  operations['listAdminPointsPlans']['parameters']['query']
>;

export type Envelope<T> = components['schemas']['BaseEnvelope'] & { data: T };

export interface RequestOptions {
  signal?: AbortSignal;
}

export interface ClientRequestOptions extends RequestOptions {
  authenticated?: boolean;
  productScoped?: boolean;
  body?: unknown;
  method?: 'DELETE' | 'GET' | 'PATCH' | 'POST';
}

export interface CreateAdminClientOptions {
  baseUrl: string;
  getAccessToken?: () => string | undefined;
  getProductKey?: () => string | undefined;
  onUnauthorized?: (error: ApiError) => void;
  createRequestId?: () => string;
  fetch?: typeof globalThis.fetch;
}

export type AdminCoupon = components['schemas']['AdminCoupon'];
export type AdminCouponPage = components['schemas']['AdminCouponPage'];
export type AdminCouponUpsertInput = components['schemas']['AdminCouponUpsertRequest'];
export type AdminCouponGrantInput = components['schemas']['AdminCouponGrantRequest'];
export type AdminUserCoupon = components['schemas']['AdminUserCoupon'];
export type AdminUserCouponPage = components['schemas']['AdminUserCouponPage'];
export type AdminCouponUsage = components['schemas']['AdminCouponUsage'];
export type AdminCouponUsagePage = components['schemas']['AdminCouponUsagePage'];
export type AdminUserMembership = components['schemas']['AdminUserMembership'];
export type AdminMembershipGrant = components['schemas']['AdminMembershipGrant'];
export type AdminMembershipGrantPage = components['schemas']['AdminMembershipGrantPage'];
export type AdminMembershipGrantInput = components['schemas']['AdminMembershipGrantRequest'];
export interface AdminMembershipGrantResult {
  grant: AdminMembershipGrant;
  membership: AdminUserMembership;
}
export interface AdminMembershipRevokeInput {
  remark?: string;
}
export type AdminOrderExtra = components['schemas']['AdminOrderExtra'];
export type AdminOrder = components['schemas']['AdminOrder'];
export type AdminOrderPage = components['schemas']['AdminOrderPage'];
export type AdminTempOrder = components['schemas']['AdminTempOrder'];
export type AdminTempOrderPage = components['schemas']['AdminTempOrderPage'];
export type AdminOrderRefund = components['schemas']['AdminOrderRefund'];
export type AdminOrderRefundPage = components['schemas']['AdminOrderRefundPage'];
export interface AdminOrderRefundInput {
  reason?: string;
}
export type AdminPaymentCallbackSetting = components['schemas']['AdminPaymentCallbackSetting'];
export interface AdminPaymentCallbackSettingUpdateInput {
  enabled: boolean;
  notifyUrl: string;
  signSecret: string;
}
export type AdminOrderCallback = components['schemas']['AdminOrderCallback'];
export type AdminOrderCallbackPage = components['schemas']['AdminOrderCallbackPage'];
export type AdminPaymentAccount = components['schemas']['AdminPaymentAccount'];
export type AdminPaymentAccountPage = components['schemas']['AdminPaymentAccountPage'];
export type AdminPaymentAccountOption = components['schemas']['AdminPaymentAccountOption'];
export type AdminPaymentAccountSaveInput = components['schemas']['AdminPaymentAccountSaveRequest'];
export type PaymentChannelsSetting = components['schemas']['PaymentChannelsSetting'];
export type AdminProductPaymentChannelsView =
  components['schemas']['AdminProductPaymentChannelsView'];

export interface ListPaymentAccountsQuery {
  page?: number;
  pageSize?: number;
  provider?: number;
  status?: number;
  keyword?: string;
}

export interface ListCouponsQuery {
  page?: number;
  pageSize?: number;
  keyword?: string;
  status?: number;
  isPublic?: boolean;
}
export interface ListUserCouponsQuery {
  page?: number;
  pageSize?: number;
  userId?: number;
  couponId?: number;
  status?: number;
}
export interface ListCouponUsagesQuery {
  page?: number;
  pageSize?: number;
  couponId?: number;
  userId?: number;
  orderNo?: string;
  status?: number;
}
export interface ListMembershipGrantsQuery {
  page?: number;
  pageSize?: number;
  userId?: number;
  sourceType?: number;
  status?: number;
  orderNo?: string;
}
export interface ListOrdersQuery {
  page?: number;
  pageSize?: number;
  userId?: number;
  orderNo?: string;
  bizOrderNo?: string;
  channelOutTradeNo?: string;
  payMchId?: string;
  onlyDuplicate?: string;
  planId?: number;
  payStatus?: number;
  fulfillStatus?: number;
}
export interface ListTempOrdersQuery {
  page?: number;
  pageSize?: number;
  userId?: number;
  orderNo?: string;
  planId?: number;
}
export interface ListOrderRefundsQuery {
  page?: number;
  pageSize?: number;
  userId?: number;
  orderNo?: string;
  refundNo?: string;
  status?: number;
}
export interface ListOrderCallbacksQuery {
  page?: number;
  pageSize?: number;
  orderNo?: string;
  eventType?: number;
  status?: number;
}
export type AdminPointSetting = components['schemas']['AdminPointSetting'];
export type AdminUserPointBucket = components['schemas']['AdminUserPointBucket'];
export type AdminUserPointsDetail = components['schemas']['AdminUserPointsDetail'];
export interface GetAdminUserPointsQuery {
  includeInactive?: boolean;
  page?: number;
  pageSize?: number;
}
export type AdminPointGrantInput = components['schemas']['AdminPointGrantRequest'];
export type AdminPointGrantResult = components['schemas']['AdminPointGrantResultEnvelope']['data'];
export type AdminPointDeductInput = components['schemas']['AdminPointDeductRequest'];
export type AdminPointDeductResult =
  components['schemas']['AdminPointDeductResultEnvelope']['data'];
export type AdminPointOpAllocation = components['schemas']['AdminPointOpAllocation'];
export type AdminPointOpItem = components['schemas']['AdminPointOpItem'];
export type AdminPointOpPage = components['schemas']['AdminPointOpListEnvelope']['data'];
export interface ListAdminPointOpsQuery {
  userId?: number;
  opType?: number;
  bizType?: number;
  status?: number;
  idempotencyKey?: string;
  refIdempotencyKey?: string;
  page?: number;
  pageSize?: number;
}
export type AdminPointLogItem = components['schemas']['AdminPointLogItem'];
export type AdminPointLogPage = components['schemas']['AdminPointLogListEnvelope']['data'];
export interface ListAdminPointLogsQuery {
  userId?: number;
  year?: number;
  bizType?: number;
  direction?: number;
  idempotencyKey?: string;
  page?: number;
  pageSize?: number;
}
export type AdminSmsScene = 'login' | 'bind';
export type AdminSmsProvider = 'log' | 'aliyun' | 'tencent';
export type AdminSmsSendStatus = 1 | 2 | 3;
export type AdminSmsLogItem = components['schemas']['AdminSmsLogItem'];
export type AdminSmsLogPage = components['schemas']['AdminSmsLogListEnvelope']['data'];
export interface ListAdminSmsLogsQuery {
  phone?: string;
  scene?: AdminSmsScene;
  status?: AdminSmsSendStatus;
  provider?: AdminSmsProvider;
  messageId?: string;
  startAt?: string;
  endAt?: string;
  page?: number;
  pageSize?: number;
}
export type AdminSmsSceneSetting = components['schemas']['AdminSmsSceneSetting'];
export type AdminSmsScenesSetting = components['schemas']['AdminSmsScenesSetting'];
export type AdminProductSmsSetting = components['schemas']['AdminProductSmsSetting'];
export type AdminGlobalSmsDefaults = components['schemas']['AdminGlobalSmsDefaults'];
export type AdminEffectiveSmsScene = components['schemas']['AdminEffectiveSmsScene'];
export type AdminEffectiveSmsScenes = components['schemas']['AdminEffectiveSmsScenes'];
export type AdminProductSmsSettingDetail = components['schemas']['AdminProductSmsSettingDetail'];
export type AdminProductSmsSettingUpdateInput =
  components['schemas']['AdminProductSmsSettingUpdateRequest'];
export interface AdminDashboardQuery {
  startDate?: string;
  endDate?: string;
}
export type AdminDashboardSummary = components['schemas']['AdminDashboardSummary'];
export type AdminDashboardTrendItem = components['schemas']['AdminDashboardTrendItem'];
export type AdminPlatformProductRankItem = components['schemas']['AdminPlatformProductRankItem'];
export type AdminPlatformDashboard = components['schemas']['AdminPlatformDashboard'];
export type AdminDashboardFunnel = components['schemas']['AdminDashboardFunnel'];
export type AdminDashboardPlanRankItem = components['schemas']['AdminDashboardPlanRankItem'];
export type AdminDashboardSourceRankItem = components['schemas']['AdminDashboardSourceRankItem'];
export type AdminProductDashboard = components['schemas']['AdminProductDashboard'];

export interface AdminClient {
  getHealth(options?: RequestOptions): Promise<HealthData>;
  login(input: LoginInput, options?: RequestOptions): Promise<LoginResult>;
  loginTotp(input: LoginTotpInput, options?: RequestOptions): Promise<LoginResult>;
  logout(options?: RequestOptions): Promise<Record<string, never>>;
  me(options?: RequestOptions): Promise<Principal>;
  getMySecurity(options?: RequestOptions): Promise<AdminSecurityStatus>;
  changeMyPassword(
    input: ChangeMyPasswordInput,
    options?: RequestOptions,
  ): Promise<Record<string, never>>;
  setupMyTotp(options?: RequestOptions): Promise<TotpSetup>;
  enableMyTotp(input: EnableTotpInput, options?: RequestOptions): Promise<AdminSecurityStatus>;
  disableMyTotp(input: DisableTotpInput, options?: RequestOptions): Promise<AdminSecurityStatus>;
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
  resetAdminTotp(id: number, options?: RequestOptions): Promise<Record<string, never>>;
  unlockAdmin(id: number, options?: RequestOptions): Promise<Record<string, never>>;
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
  listProducts(query?: ListProductsQuery, options?: RequestOptions): Promise<ProductPage>;
  listProductOptions(options?: RequestOptions): Promise<ProductOption[]>;
  getProduct(id: number, options?: RequestOptions): Promise<Product>;
  createProduct(input: ProductCreateInput, options?: RequestOptions): Promise<Product>;
  updateProduct(id: number, input: ProductUpdateInput, options?: RequestOptions): Promise<Product>;
  provisionProduct(id: number, options?: RequestOptions): Promise<Product>;
  listMaintenanceNotices(
    query?: ListMaintenanceNoticesQuery,
    options?: RequestOptions,
  ): Promise<MaintenanceNoticePage>;
  createMaintenanceNotice(
    input: MaintenanceNoticeCreateInput,
    options?: RequestOptions,
  ): Promise<MaintenanceNotice>;
  updateMaintenanceNotice(
    id: number,
    input: MaintenanceNoticeUpdateInput,
    options?: RequestOptions,
  ): Promise<MaintenanceNotice>;
  deleteMaintenanceNotice(id: number, options?: RequestOptions): Promise<Record<string, never>>;
  listProductUsers(
    query?: ListProductUsersQuery,
    options?: RequestOptions,
  ): Promise<ProductUserPage>;
  createProductUser(input: ProductUserCreateInput, options?: RequestOptions): Promise<ProductUser>;
  getProductUser(id: number, options?: RequestOptions): Promise<ProductUser>;
  updateProductUser(
    id: number,
    input: ProductUserUpdateInput,
    options?: RequestOptions,
  ): Promise<ProductUser>;
  resetProductUserPassword(
    id: number,
    input: ProductUserResetPasswordInput,
    options?: RequestOptions,
  ): Promise<Record<string, never>>;
  cancelProductUser(
    id: number,
    input?: ProductUserCancelInput,
    options?: RequestOptions,
  ): Promise<ProductUser>;
  listProductUserOperationLogs(
    id: number,
    query?: ListProductUserOperationLogsQuery,
    options?: RequestOptions,
  ): Promise<ProductUserOperationLogPage>;
  listProductUserSessions(
    id: number,
    query?: ListProductUserSessionsQuery,
    options?: RequestOptions,
  ): Promise<ProductUserSessionPage>;
  revokeProductUserSessions(
    id: number,
    input?: ProductUserRevokeSessionsInput,
    options?: RequestOptions,
  ): Promise<Record<string, never>>;
  getProductAuthSetting(options?: RequestOptions): Promise<ProductAuthSetting>;
  updateProductAuthSetting(
    input: ProductAuthSettingUpdateInput,
    options?: RequestOptions,
  ): Promise<ProductAuthSetting>;
  listSources(query?: ListSourcesQuery, options?: RequestOptions): Promise<SourcePage>;
  createSource(input: SourceCreateInput, options?: RequestOptions): Promise<Source>;
  deleteSource(id: number, options?: RequestOptions): Promise<Record<string, never>>;
  listSourceDailyStats(
    query?: ListSourceDailyStatsQuery,
    options?: RequestOptions,
  ): Promise<SourceDailyStatItem[]>;
  listSourceEventLogs(
    query?: ListSourceEventLogsQuery,
    options?: RequestOptions,
  ): Promise<SourceEventLogPage>;
  batchQuery(input: BatchQueryInput, options?: RequestOptions): Promise<BatchQueryData>;
  encryptCryptoPayload(
    input: AdminCryptoEncryptInput,
    options?: RequestOptions,
  ): Promise<AdminCryptoEncryptResult>;
  decryptCryptoPayload(
    input: AdminCryptoDecryptInput,
    options?: RequestOptions,
  ): Promise<AdminCryptoDecryptResult>;
  listOAuthSubjects(
    query?: ListOAuthSubjectsQuery,
    options?: RequestOptions,
  ): Promise<OAuthSubject[]>;
  createOAuthSubject(
    input: OAuthSubjectCreateInput,
    options?: RequestOptions,
  ): Promise<OAuthSubject>;
  updateOAuthSubject(
    id: number,
    input: OAuthSubjectUpdateInput,
    options?: RequestOptions,
  ): Promise<OAuthSubject>;
  deleteOAuthSubject(id: number, options?: RequestOptions): Promise<Record<string, never>>;
  listOAuthApps(query?: ListOAuthAppsQuery, options?: RequestOptions): Promise<OAuthApp[]>;
  listOAuthAppOptions(options?: RequestOptions): Promise<OAuthAppOptions>;
  createOAuthApp(input: OAuthAppCreateInput, options?: RequestOptions): Promise<OAuthApp>;
  updateOAuthApp(
    id: number,
    input: OAuthAppUpdateInput,
    options?: RequestOptions,
  ): Promise<OAuthApp>;
  deleteOAuthApp(id: number, options?: RequestOptions): Promise<Record<string, never>>;
  getProductOAuthSetting(options?: RequestOptions): Promise<ProductOAuthSetting>;
  updateProductOAuthSetting(
    input: ProductOAuthSettingUpdateInput,
    options?: RequestOptions,
  ): Promise<ProductOAuthSetting>;
  listMembershipPlans(
    query?: ListMembershipPlansQuery,
    options?: RequestOptions,
  ): Promise<AdminMembershipPlanPage>;
  getMembershipPlan(id: number, options?: RequestOptions): Promise<AdminMembershipPlan>;
  createMembershipPlan(
    input: AdminMembershipPlanCreateInput,
    options?: RequestOptions,
  ): Promise<AdminMembershipPlan>;
  updateMembershipPlan(
    id: number,
    input: AdminMembershipPlanUpdateInput,
    options?: RequestOptions,
  ): Promise<AdminMembershipPlan>;
  deleteMembershipPlan(id: number, options?: RequestOptions): Promise<Record<string, never>>;
  listPointsPlans(
    query?: ListPointsPlansQuery,
    options?: RequestOptions,
  ): Promise<AdminPointsPlanPage>;
  getPointsPlan(id: number, options?: RequestOptions): Promise<AdminPointsPlan>;
  createPointsPlan(
    input: AdminPointsPlanCreateInput,
    options?: RequestOptions,
  ): Promise<AdminPointsPlan>;
  updatePointsPlan(
    id: number,
    input: AdminPointsPlanUpdateInput,
    options?: RequestOptions,
  ): Promise<AdminPointsPlan>;
  deletePointsPlan(id: number, options?: RequestOptions): Promise<Record<string, never>>;
  listCoupons(query?: ListCouponsQuery, options?: RequestOptions): Promise<AdminCouponPage>;
  getCoupon(id: number, options?: RequestOptions): Promise<AdminCoupon>;
  createCoupon(input: AdminCouponUpsertInput, options?: RequestOptions): Promise<AdminCoupon>;
  updateCoupon(
    id: number,
    input: AdminCouponUpsertInput,
    options?: RequestOptions,
  ): Promise<AdminCoupon>;
  deleteCoupon(id: number, options?: RequestOptions): Promise<Record<string, never>>;
  grantCoupon(
    id: number,
    input: AdminCouponGrantInput,
    options?: RequestOptions,
  ): Promise<AdminUserCoupon>;
  listUserCoupons(
    query?: ListUserCouponsQuery,
    options?: RequestOptions,
  ): Promise<AdminUserCouponPage>;
  revokeUserCoupon(id: number, options?: RequestOptions): Promise<Record<string, never>>;
  listCouponUsages(
    query?: ListCouponUsagesQuery,
    options?: RequestOptions,
  ): Promise<AdminCouponUsagePage>;
  getUserMembership(userId: number, options?: RequestOptions): Promise<AdminUserMembership>;
  listMembershipGrants(
    query?: ListMembershipGrantsQuery,
    options?: RequestOptions,
  ): Promise<AdminMembershipGrantPage>;
  grantMembership(
    input: AdminMembershipGrantInput,
    options?: RequestOptions,
  ): Promise<AdminMembershipGrantResult>;
  revokeMembershipGrant(
    id: number,
    input?: AdminMembershipRevokeInput,
    options?: RequestOptions,
  ): Promise<AdminUserMembership>;
  listOrders(query?: ListOrdersQuery, options?: RequestOptions): Promise<AdminOrderPage>;
  getOrder(id: number, options?: RequestOptions): Promise<AdminOrder>;
  listTempOrders(
    query?: ListTempOrdersQuery,
    options?: RequestOptions,
  ): Promise<AdminTempOrderPage>;
  refundOrder(
    id: number,
    input?: AdminOrderRefundInput,
    options?: RequestOptions,
  ): Promise<AdminOrderRefund>;
  retryOrderFulfill(id: number, options?: RequestOptions): Promise<AdminOrder>;
  syncTempOrderPay(id: number, options?: RequestOptions): Promise<AdminOrder>;
  listOrderRefunds(
    query?: ListOrderRefundsQuery,
    options?: RequestOptions,
  ): Promise<AdminOrderRefundPage>;
  getPaymentCallbackSetting(options?: RequestOptions): Promise<AdminPaymentCallbackSetting>;
  updatePaymentCallbackSetting(
    input: AdminPaymentCallbackSettingUpdateInput,
    options?: RequestOptions,
  ): Promise<AdminPaymentCallbackSetting>;
  listOrderCallbacks(
    query?: ListOrderCallbacksQuery,
    options?: RequestOptions,
  ): Promise<AdminOrderCallbackPage>;
  retryOrderCallback(id: number, options?: RequestOptions): Promise<AdminOrderCallback>;
  listPaymentAccounts(
    query?: ListPaymentAccountsQuery,
    options?: RequestOptions,
  ): Promise<AdminPaymentAccountPage>;
  listPaymentAccountOptions(
    provider?: number,
    options?: RequestOptions,
  ): Promise<{ items: AdminPaymentAccountOption[] }>;
  createPaymentAccount(
    input: AdminPaymentAccountSaveInput,
    options?: RequestOptions,
  ): Promise<AdminPaymentAccount>;
  updatePaymentAccount(
    id: number,
    input: AdminPaymentAccountSaveInput,
    options?: RequestOptions,
  ): Promise<AdminPaymentAccount>;
  deletePaymentAccount(id: number, options?: RequestOptions): Promise<{ deleted: boolean }>;
  getProductPaymentChannels(options?: RequestOptions): Promise<AdminProductPaymentChannelsView>;
  updateProductPaymentChannels(
    input: PaymentChannelsSetting,
    options?: RequestOptions,
  ): Promise<AdminProductPaymentChannelsView>;
  getPointsSetting(options?: RequestOptions): Promise<AdminPointSetting>;
  updatePointsSetting(
    input: AdminPointSetting,
    options?: RequestOptions,
  ): Promise<AdminPointSetting>;
  getUserPoints(
    userId: number,
    query?: GetAdminUserPointsQuery,
    options?: RequestOptions,
  ): Promise<AdminUserPointsDetail>;
  grantUserPoints(
    input: AdminPointGrantInput,
    options?: RequestOptions,
  ): Promise<AdminPointGrantResult>;
  deductUserPoints(
    input: AdminPointDeductInput,
    options?: RequestOptions,
  ): Promise<AdminPointDeductResult>;
  listPointOps(query?: ListAdminPointOpsQuery, options?: RequestOptions): Promise<AdminPointOpPage>;
  requeuePointOp(id: number, options?: RequestOptions): Promise<AdminPointOpItem>;
  listPointLogs(
    query?: ListAdminPointLogsQuery,
    options?: RequestOptions,
  ): Promise<AdminPointLogPage>;
  listSmsLogs(query?: ListAdminSmsLogsQuery, options?: RequestOptions): Promise<AdminSmsLogPage>;
  getProductSmsSetting(options?: RequestOptions): Promise<AdminProductSmsSettingDetail>;
  updateProductSmsSetting(
    input: AdminProductSmsSettingUpdateInput,
    options?: RequestOptions,
  ): Promise<AdminProductSmsSettingDetail>;
  getPlatformDashboard(
    query?: AdminDashboardQuery,
    options?: RequestOptions,
  ): Promise<AdminPlatformDashboard>;
  getProductDashboard(
    query?: AdminDashboardQuery,
    options?: RequestOptions,
  ): Promise<AdminProductDashboard>;
}
