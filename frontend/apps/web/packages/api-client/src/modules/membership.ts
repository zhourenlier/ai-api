/**
 * 模块说明：Web 客户端 SDK 会员模块（查询个人实时会员双态与版本授权记录）。
 */
import { appendQuery } from '../core/query';
import type { InternalRequestOptions } from '../core/transport';
import type {
  ClientMembershipGrantPage,
  ClientMembershipSummary,
  PageQuery,
  RequestOptions,
} from '../types';

export interface MembershipModule {
  getMine(options?: RequestOptions): Promise<ClientMembershipSummary>;
  listMyGrants(query?: PageQuery, options?: RequestOptions): Promise<ClientMembershipGrantPage>;
}

/** 创建客户端个人会员状态与授权账本查询模块。 */
export function createMembershipModule(
  request: <T>(path: string, opts?: InternalRequestOptions) => Promise<T>,
): MembershipModule {
  return Object.freeze<MembershipModule>({
    getMine: (options = {}) =>
      request<ClientMembershipSummary>('/api/v1/users/me/membership', {
        ...options,
        method: 'GET',
        productScoped: true,
      }),
    listMyGrants: (query = {}, options = {}) =>
      request<ClientMembershipGrantPage>(
        appendQuery('/api/v1/users/me/membership-grants', {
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
