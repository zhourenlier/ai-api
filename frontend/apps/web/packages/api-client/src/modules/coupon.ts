/**
 * 模块说明：Web 客户端 SDK 优惠券模块（公开可领券列表、领券、口令兑券与我的优惠券分页查询）。
 */
import { appendQuery } from '../core/query';
import type { InternalRequestOptions } from '../core/transport';
import type {
  ClientCoupon,
  ClientCouponListData,
  ClientUserCoupon,
  ClientUserCouponPage,
  ListMyCouponsQuery,
  RequestOptions,
} from '../types';

export interface CouponModule {
  listPublic(options?: RequestOptions): Promise<ClientCoupon[]>;
  claim(couponId: number, options?: RequestOptions): Promise<ClientUserCoupon>;
  redeem(code: string, options?: RequestOptions): Promise<ClientUserCoupon>;
  listMine(query?: ListMyCouponsQuery, options?: RequestOptions): Promise<ClientUserCouponPage>;
}

/** 创建客户端优惠券领券与我的优惠券查询模块。 */
export function createCouponModule(
  request: <T>(path: string, opts?: InternalRequestOptions) => Promise<T>,
): CouponModule {
  return Object.freeze<CouponModule>({
    listPublic: async (options = {}) => {
      const data = await request<ClientCouponListData>('/api/v1/coupons', {
        ...options,
        method: 'GET',
        productScoped: true,
      });
      return data.items;
    },
    claim: (couponId, options = {}) =>
      request<ClientUserCoupon>(`/api/v1/coupons/${couponId}/claim`, {
        ...options,
        method: 'POST',
        productScoped: true,
      }),
    redeem: (code, options = {}) =>
      request<ClientUserCoupon>('/api/v1/coupons/redeem', {
        ...options,
        method: 'POST',
        body: { code },
        productScoped: true,
      }),
    listMine: (query = {}, options = {}) =>
      request<ClientUserCouponPage>(
        appendQuery('/api/v1/users/me/coupons', {
          status: query.status,
          page: query.page,
          pageSize: query.pageSize,
        }),
        {
          ...options,
          method: 'GET',
          productScoped: true,
        },
      ),
  });
}
