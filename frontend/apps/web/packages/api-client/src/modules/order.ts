/**
 * 模块说明：Web 客户端 SDK 订单与免付模块（单套餐试算、创建临时单、优惠券/0元免付确认与订单查询）。
 */
import type { InternalRequestOptions } from '../core/transport';
import type {
  ClientOrderCreateInput,
  ClientOrderPage,
  ClientOrderPreview,
  ClientOrderPreviewInput,
  ClientOrderView,
  OrderCheckoutSummary,
  OrderPayInitiateInput,
  OrderPayInitiateResult,
  OrderPaySyncInput,
  PageQuery,
  RequestOptions,
} from '../types';

export interface OrderModule {
  preview(input: ClientOrderPreviewInput, options?: RequestOptions): Promise<ClientOrderPreview>;
  create(input: ClientOrderCreateInput, options?: RequestOptions): Promise<ClientOrderView>;
  payByCoupon(orderNo: string, options?: RequestOptions): Promise<ClientOrderView>;
  getCheckoutSummary(
    orderNo: string,
    payToken?: string,
    options?: RequestOptions,
  ): Promise<OrderCheckoutSummary>;
  initiatePay(
    input: OrderPayInitiateInput,
    options?: RequestOptions,
  ): Promise<OrderPayInitiateResult>;
  syncPay(input: OrderPaySyncInput, options?: RequestOptions): Promise<ClientOrderView>;
  listMine(query?: PageQuery, options?: RequestOptions): Promise<ClientOrderPage>;
  getDetail(orderNo: string, options?: RequestOptions): Promise<ClientOrderView>;
}

/** 创建客户端订单试算、创建临时单与优惠券免付模块。 */
export function createOrderModule(
  request: <T>(path: string, opts?: InternalRequestOptions) => Promise<T>,
): OrderModule {
  return Object.freeze<OrderModule>({
    preview: (input, options = {}) =>
      request<ClientOrderPreview>('/api/v1/orders/preview', {
        ...options,
        method: 'POST',
        body: input,
        productScoped: true,
      }),
    create: (input, options = {}) =>
      request<ClientOrderView>('/api/v1/orders', {
        ...options,
        method: 'POST',
        body: input,
        productScoped: true,
      }),
    payByCoupon: (orderNo, options = {}) =>
      request<ClientOrderView>('/api/v1/orders/pay/coupon', {
        ...options,
        method: 'POST',
        body: { orderNo },
        productScoped: true,
      }),
    getCheckoutSummary: (orderNo, payToken, options = {}) => {
      const params = new URLSearchParams({ orderNo });
      if (payToken) params.set('payToken', payToken);
      return request<OrderCheckoutSummary>(`/api/v1/orders/checkout?${params.toString()}`, {
        ...options,
        method: 'GET',
        productScoped: true,
      });
    },
    initiatePay: (input, options = {}) =>
      request<OrderPayInitiateResult>('/api/v1/orders/pay/initiate', {
        ...options,
        method: 'POST',
        body: input,
        productScoped: true,
      }),
    syncPay: (input, options = {}) =>
      request<ClientOrderView>('/api/v1/orders/pay/sync', {
        ...options,
        method: 'POST',
        body: input,
        productScoped: true,
      }),
    listMine: (query = {}, options = {}) => {
      const params = new URLSearchParams();
      if (query.page !== undefined) params.set('page', String(query.page));
      if (query.pageSize !== undefined) params.set('pageSize', String(query.pageSize));
      const qs = params.toString();
      return request<ClientOrderPage>(`/api/v1/orders${qs ? `?${qs}` : ''}`, {
        ...options,
        method: 'GET',
        productScoped: true,
      });
    },
    getDetail: (orderNo, options = {}) =>
      request<ClientOrderView>(`/api/v1/orders/detail?orderNo=${encodeURIComponent(orderNo)}`, {
        ...options,
        method: 'GET',
        productScoped: true,
      }),
  });
}
