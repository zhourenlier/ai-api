/**
 * 模块说明：Admin SDK 会员授权管理模块（查询用户实时会员双态、授权账本、手动授权与撤销回收）。
 */
import type {
  AdminClient,
  AdminMembershipGrantPage,
  AdminMembershipGrantResult,
  AdminUserMembership,
} from '../types';
import { appendQuery } from './query';
import type { AdminRequestFn } from './system';

export type AdminMembershipMethods = Pick<
  AdminClient,
  'getUserMembership' | 'listMembershipGrants' | 'grantMembership' | 'revokeMembershipGrant'
>;

/** 构建管理端用户会员状态与版本授权账本接口集。 */
export function createAdminMembershipModule(request: AdminRequestFn): AdminMembershipMethods {
  return {
    getUserMembership: (userId, opts) =>
      request<AdminUserMembership>(`/admin/v1/product-users/${userId}/membership`, {
        ...opts,
        authenticated: true,
        productScoped: true,
      }),
    listMembershipGrants: (query = {}, opts) =>
      request<AdminMembershipGrantPage>(appendQuery('/admin/v1/membership-grants', query), {
        ...opts,
        authenticated: true,
        productScoped: true,
      }),
    grantMembership: (input, opts) =>
      request<AdminMembershipGrantResult>('/admin/v1/membership-grants', {
        ...opts,
        method: 'POST',
        body: input,
        authenticated: true,
        productScoped: true,
      }),
    revokeMembershipGrant: (id, input = {}, opts) =>
      request<AdminUserMembership>(`/admin/v1/membership-grants/${id}/revoke`, {
        ...opts,
        method: 'POST',
        body: input,
        authenticated: true,
        productScoped: true,
      }),
  };
}
