/**
 * 模块说明：Admin SDK 平台级全局支付账号池与产品级支付渠道配置模块。
 */
import type {
  AdminClient,
  AdminPaymentAccount,
  AdminPaymentAccountOption,
  AdminPaymentAccountPage,
  AdminProductPaymentChannelsView,
} from '../types';
import { appendQuery } from './query';
import type { AdminRequestFn } from './system';

export type AdminPaymentAccountMethods = Pick<
  AdminClient,
  | 'listPaymentAccounts'
  | 'listPaymentAccountOptions'
  | 'createPaymentAccount'
  | 'updatePaymentAccount'
  | 'deletePaymentAccount'
  | 'getProductPaymentChannels'
  | 'updateProductPaymentChannels'
>;

/** 构建管理端全局支付账号池与产品支付渠道设置接口集。 */
export function createAdminPaymentAccountModule(
  request: AdminRequestFn,
): AdminPaymentAccountMethods {
  return {
    listPaymentAccounts: (query = {}, opts) =>
      request<AdminPaymentAccountPage>(appendQuery('/admin/v1/payment-accounts', query), {
        ...opts,
        authenticated: true,
      }),
    listPaymentAccountOptions: (provider, opts) =>
      request<{ items: AdminPaymentAccountOption[] }>(
        appendQuery('/admin/v1/payment-accounts/options', provider ? { provider } : {}),
        {
          ...opts,
          authenticated: true,
        },
      ),
    createPaymentAccount: (input, opts) =>
      request<AdminPaymentAccount>('/admin/v1/payment-accounts', {
        ...opts,
        method: 'POST',
        body: input,
        authenticated: true,
      }),
    updatePaymentAccount: (id, input, opts) =>
      request<AdminPaymentAccount>(`/admin/v1/payment-accounts/${id}`, {
        ...opts,
        method: 'PATCH',
        body: input,
        authenticated: true,
      }),
    deletePaymentAccount: (id, opts) =>
      request<{ deleted: boolean }>(`/admin/v1/payment-accounts/${id}`, {
        ...opts,
        method: 'DELETE',
        authenticated: true,
      }),
    getProductPaymentChannels: (opts) =>
      request<AdminProductPaymentChannelsView>('/admin/v1/product-settings/payment-channels', {
        ...opts,
        authenticated: true,
        productScoped: true,
      }),
    updateProductPaymentChannels: (input, opts) =>
      request<AdminProductPaymentChannelsView>('/admin/v1/product-settings/payment-channels', {
        ...opts,
        method: 'PATCH',
        body: input,
        authenticated: true,
        productScoped: true,
      }),
  };
}
