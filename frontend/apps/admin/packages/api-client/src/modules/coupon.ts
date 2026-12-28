/**
 * 模块说明：Admin SDK 优惠券管理模块（模板 CRUD、定向派发、用户持券明细/作废与核销退回记录查询）。
 */
import type {
  AdminClient,
  AdminCoupon,
  AdminCouponPage,
  AdminCouponUsagePage,
  AdminUserCoupon,
  AdminUserCouponPage,
} from '../types';
import { appendQuery } from './query';
import type { AdminRequestFn } from './system';

export type AdminCouponMethods = Pick<
  AdminClient,
  | 'listCoupons'
  | 'getCoupon'
  | 'createCoupon'
  | 'updateCoupon'
  | 'deleteCoupon'
  | 'grantCoupon'
  | 'listUserCoupons'
  | 'revokeUserCoupon'
  | 'listCouponUsages'
>;

/** 构建管理端优惠券模板、发券与核销查询接口集。 */
export function createAdminCouponModule(request: AdminRequestFn): AdminCouponMethods {
  return {
    listCoupons: (query = {}, opts) =>
      request<AdminCouponPage>(appendQuery('/admin/v1/coupons', query), {
        ...opts,
        authenticated: true,
        productScoped: true,
      }),
    getCoupon: (id, opts) =>
      request<AdminCoupon>(`/admin/v1/coupons/${id}`, {
        ...opts,
        authenticated: true,
        productScoped: true,
      }),
    createCoupon: (input, opts) =>
      request<AdminCoupon>('/admin/v1/coupons', {
        ...opts,
        method: 'POST',
        body: input,
        authenticated: true,
        productScoped: true,
      }),
    updateCoupon: (id, input, opts) =>
      request<AdminCoupon>(`/admin/v1/coupons/${id}`, {
        ...opts,
        method: 'PATCH',
        body: input,
        authenticated: true,
        productScoped: true,
      }),
    deleteCoupon: (id, opts) =>
      request<Record<string, never>>(`/admin/v1/coupons/${id}`, {
        ...opts,
        method: 'DELETE',
        authenticated: true,
        productScoped: true,
      }),
    grantCoupon: (id, input, opts) =>
      request<AdminUserCoupon>(`/admin/v1/coupons/${id}/grant`, {
        ...opts,
        method: 'POST',
        body: input,
        authenticated: true,
        productScoped: true,
      }),
    listUserCoupons: (query = {}, opts) =>
      request<AdminUserCouponPage>(appendQuery('/admin/v1/user-coupons', query), {
        ...opts,
        authenticated: true,
        productScoped: true,
      }),
    revokeUserCoupon: (id, opts) =>
      request<Record<string, never>>(`/admin/v1/user-coupons/${id}/revoke`, {
        ...opts,
        method: 'POST',
        authenticated: true,
        productScoped: true,
      }),
    listCouponUsages: (query = {}, opts) =>
      request<AdminCouponUsagePage>(appendQuery('/admin/v1/coupon-usages', query), {
        ...opts,
        authenticated: true,
        productScoped: true,
      }),
  };
}
