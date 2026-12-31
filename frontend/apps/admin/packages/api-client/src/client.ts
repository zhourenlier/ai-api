/**
 * 模块说明：管理端私有 API Client 组装工厂，聚合系统、产品、产品用户与推广统计 4 个高内聚子模块。
 */
import { createAdminAnalyticsModule } from './modules/analytics';
import { createAdminCouponModule } from './modules/coupon';
import { createAdminCryptoModule } from './modules/crypto';
import { createAdminDashboardModule } from './modules/dashboard';
import { createAdminMembershipModule } from './modules/membership';
import { createAdminOAuthModule } from './modules/oauth';
import { createAdminOrderModule } from './modules/order';
import { createAdminPaymentAccountModule } from './modules/payment-account';
import { createAdminPlanModule } from './modules/plan';
import { createAdminPointModule } from './modules/point';
import { createAdminProductModule } from './modules/product';
import { createAdminProductUserModule } from './modules/product-user';
import { createAdminSmsModule } from './modules/sms';
import { createAdminSystemModule } from './modules/system';
import { createAdminTransport } from './transport';
import type { AdminClient, CreateAdminClientOptions } from './types';

/** 创建管理端强类型 API 客户端实例，支持自动注入 Bearer Token 与产品上下文 X-Product-Key。 */
export function createAdminClient(options: CreateAdminClientOptions): AdminClient {
  const request = createAdminTransport(options);
  return {
    ...createAdminSystemModule(request),
    ...createAdminProductModule(request),
    ...createAdminProductUserModule(request),
    ...createAdminAnalyticsModule(request),
    ...createAdminCryptoModule(request),
    ...createAdminOAuthModule(request),
    ...createAdminPlanModule(request),
    ...createAdminCouponModule(request),
    ...createAdminMembershipModule(request),
    ...createAdminOrderModule(request),
    ...createAdminPaymentAccountModule(request),
    ...createAdminPointModule(request),
    ...createAdminSmsModule(request),
    ...createAdminDashboardModule(request),
  };
}
