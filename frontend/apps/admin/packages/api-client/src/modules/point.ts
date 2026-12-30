/**
 * 模块说明：Admin SDK 会员积分管理模块（产品活动积分规则设置、用户积分批次查看、手动发分与按年流水检索）。
 */
import type {
  AdminClient,
  AdminPointDeductResult,
  AdminPointGrantResult,
  AdminPointLogPage,
  AdminPointOpItem,
  AdminPointOpPage,
  AdminPointSetting,
  AdminUserPointsDetail,
} from '../types';
import { appendQuery } from './query';
import type { AdminRequestFn } from './system';

export type AdminPointMethods = Pick<
  AdminClient,
  | 'getPointsSetting'
  | 'updatePointsSetting'
  | 'getUserPoints'
  | 'grantUserPoints'
  | 'deductUserPoints'
  | 'listPointOps'
  | 'requeuePointOp'
  | 'listPointLogs'
>;

/** 构建管理端会员积分设置、用户分页批次详情、手动发分/核减、操作单排查重推与按年流水接口集。 */
export function createAdminPointModule(request: AdminRequestFn): AdminPointMethods {
  return {
    getPointsSetting: (opts) =>
      request<AdminPointSetting>('/admin/v1/product-settings/points', {
        ...opts,
        authenticated: true,
        productScoped: true,
      }),
    updatePointsSetting: (input, opts) =>
      request<AdminPointSetting>('/admin/v1/product-settings/points', {
        ...opts,
        method: 'PATCH',
        body: input,
        authenticated: true,
        productScoped: true,
      }),
    getUserPoints: (userId, query = {}, opts) =>
      request<AdminUserPointsDetail>(
        appendQuery(`/admin/v1/product-users/${userId}/points`, query),
        {
          ...opts,
          authenticated: true,
          productScoped: true,
        },
      ),
    grantUserPoints: (input, opts) =>
      request<AdminPointGrantResult>('/admin/v1/point-grants', {
        ...opts,
        method: 'POST',
        body: input,
        authenticated: true,
        productScoped: true,
      }),
    deductUserPoints: (input, opts) =>
      request<AdminPointDeductResult>('/admin/v1/point-deductions', {
        ...opts,
        method: 'POST',
        body: input,
        authenticated: true,
        productScoped: true,
      }),
    listPointOps: (query = {}, opts) =>
      request<AdminPointOpPage>(appendQuery('/admin/v1/point-ops', query), {
        ...opts,
        authenticated: true,
        productScoped: true,
      }),
    requeuePointOp: (id, opts) =>
      request<AdminPointOpItem>(`/admin/v1/point-ops/${id}/requeue`, {
        ...opts,
        method: 'POST',
        authenticated: true,
        productScoped: true,
      }),
    listPointLogs: (query = {}, opts) =>
      request<AdminPointLogPage>(appendQuery('/admin/v1/point-logs', query), {
        ...opts,
        authenticated: true,
        productScoped: true,
      }),
  };
}
