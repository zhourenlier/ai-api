/**
 * 模块说明：Admin SDK 套餐管理模块（会员套餐与积分套餐各自独立接口，均支持软删除与子产品隔离）。
 */
import type {
  AdminClient,
  AdminMembershipPlan,
  AdminMembershipPlanPage,
  AdminPointsPlan,
  AdminPointsPlanPage,
} from '../types';
import { appendQuery } from './query';
import type { AdminRequestFn } from './system';

export type AdminPlanMethods = Pick<
  AdminClient,
  | 'listMembershipPlans'
  | 'getMembershipPlan'
  | 'createMembershipPlan'
  | 'updateMembershipPlan'
  | 'deleteMembershipPlan'
  | 'listPointsPlans'
  | 'getPointsPlan'
  | 'createPointsPlan'
  | 'updatePointsPlan'
  | 'deletePointsPlan'
>;

/** 构建管理端会员套餐与积分套餐 CRUD 接口集。 */
export function createAdminPlanModule(request: AdminRequestFn): AdminPlanMethods {
  return {
    listMembershipPlans: (query = {}, opts) =>
      request<AdminMembershipPlanPage>(appendQuery('/admin/v1/membership-plans', query), {
        ...opts,
        authenticated: true,
        productScoped: true,
      }),
    getMembershipPlan: (id, opts) =>
      request<AdminMembershipPlan>(`/admin/v1/membership-plans/${id}`, {
        ...opts,
        authenticated: true,
        productScoped: true,
      }),
    createMembershipPlan: (input, opts) =>
      request<AdminMembershipPlan>('/admin/v1/membership-plans', {
        ...opts,
        method: 'POST',
        body: input,
        authenticated: true,
        productScoped: true,
      }),
    updateMembershipPlan: (id, input, opts) =>
      request<AdminMembershipPlan>(`/admin/v1/membership-plans/${id}`, {
        ...opts,
        method: 'PATCH',
        body: input,
        authenticated: true,
        productScoped: true,
      }),
    deleteMembershipPlan: (id, opts) =>
      request<Record<string, never>>(`/admin/v1/membership-plans/${id}`, {
        ...opts,
        method: 'DELETE',
        authenticated: true,
        productScoped: true,
      }),
    listPointsPlans: (query = {}, opts) =>
      request<AdminPointsPlanPage>(appendQuery('/admin/v1/points-plans', query), {
        ...opts,
        authenticated: true,
        productScoped: true,
      }),
    getPointsPlan: (id, opts) =>
      request<AdminPointsPlan>(`/admin/v1/points-plans/${id}`, {
        ...opts,
        authenticated: true,
        productScoped: true,
      }),
    createPointsPlan: (input, opts) =>
      request<AdminPointsPlan>('/admin/v1/points-plans', {
        ...opts,
        method: 'POST',
        body: input,
        authenticated: true,
        productScoped: true,
      }),
    updatePointsPlan: (id, input, opts) =>
      request<AdminPointsPlan>(`/admin/v1/points-plans/${id}`, {
        ...opts,
        method: 'PATCH',
        body: input,
        authenticated: true,
        productScoped: true,
      }),
    deletePointsPlan: (id, opts) =>
      request<Record<string, never>>(`/admin/v1/points-plans/${id}`, {
        ...opts,
        method: 'DELETE',
        authenticated: true,
        productScoped: true,
      }),
  };
}
