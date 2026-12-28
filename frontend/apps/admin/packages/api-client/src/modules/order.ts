/**
 * 模块说明：Admin SDK 订单、退款、滞留履约补发、全局回调设置与回调监控重推模块。
 */
import type {
  AdminClient,
  AdminOrder,
  AdminOrderCallback,
  AdminOrderCallbackPage,
  AdminOrderPage,
  AdminOrderRefund,
  AdminOrderRefundPage,
  AdminPaymentCallbackSetting,
  AdminTempOrderPage,
} from '../types';
import { appendQuery } from './query';
import type { AdminRequestFn } from './system';

export type AdminOrderMethods = Pick<
  AdminClient,
  | 'listOrders'
  | 'getOrder'
  | 'listTempOrders'
  | 'refundOrder'
  | 'retryOrderFulfill'
  | 'syncTempOrderPay'
  | 'listOrderRefunds'
  | 'getPaymentCallbackSetting'
  | 'updatePaymentCallbackSetting'
  | 'listOrderCallbacks'
  | 'retryOrderCallback'
>;

/** 构建管理端订单、退款与异步回调监控接口集。 */
export function createAdminOrderModule(request: AdminRequestFn): AdminOrderMethods {
  return {
    listOrders: (query = {}, opts) =>
      request<AdminOrderPage>(appendQuery('/admin/v1/orders', query), {
        ...opts,
        authenticated: true,
        productScoped: true,
      }),
    getOrder: (id, opts) =>
      request<AdminOrder>(`/admin/v1/orders/${id}`, {
        ...opts,
        authenticated: true,
        productScoped: true,
      }),
    listTempOrders: (query = {}, opts) =>
      request<AdminTempOrderPage>(appendQuery('/admin/v1/temp-orders', query), {
        ...opts,
        authenticated: true,
        productScoped: true,
      }),
    refundOrder: (id, input = {}, opts) =>
      request<AdminOrderRefund>(`/admin/v1/orders/${id}/refund`, {
        ...opts,
        method: 'POST',
        body: input,
        authenticated: true,
        productScoped: true,
      }),
    retryOrderFulfill: (id, opts) =>
      request<AdminOrder>(`/admin/v1/orders/${id}/retry-fulfill`, {
        ...opts,
        method: 'POST',
        authenticated: true,
        productScoped: true,
      }),
    syncTempOrderPay: (id, opts) =>
      request<AdminOrder>(`/admin/v1/temp-orders/${id}/sync-pay`, {
        ...opts,
        method: 'POST',
        authenticated: true,
        productScoped: true,
      }),
    listOrderRefunds: (query = {}, opts) =>
      request<AdminOrderRefundPage>(appendQuery('/admin/v1/order-refunds', query), {
        ...opts,
        authenticated: true,
        productScoped: true,
      }),
    getPaymentCallbackSetting: (opts) =>
      request<AdminPaymentCallbackSetting>('/admin/v1/product-settings/payment-callback', {
        ...opts,
        authenticated: true,
        productScoped: true,
      }),
    updatePaymentCallbackSetting: (input, opts) =>
      request<AdminPaymentCallbackSetting>('/admin/v1/product-settings/payment-callback', {
        ...opts,
        method: 'PATCH',
        body: input,
        authenticated: true,
        productScoped: true,
      }),
    listOrderCallbacks: (query = {}, opts) =>
      request<AdminOrderCallbackPage>(appendQuery('/admin/v1/order-callbacks', query), {
        ...opts,
        authenticated: true,
        productScoped: true,
      }),
    retryOrderCallback: (id, opts) =>
      request<AdminOrderCallback>(`/admin/v1/order-callbacks/${id}/retry`, {
        ...opts,
        method: 'POST',
        authenticated: true,
        productScoped: true,
      }),
  };
}
