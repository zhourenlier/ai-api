/**
 * 模块说明：Web 客户端 SDK 会员积分模块（查询个人实时积分汇总与按年分页积分变动记录，支持 2 位小数）。
 */
import { appendQuery } from '../core/query';
import type { InternalRequestOptions } from '../core/transport';
import type {
  ClientPointLogPage,
  ClientPointSummary,
  ListMyPointLogsQuery,
  RequestOptions,
} from '../types';

export interface PointModule {
  getMine(options?: RequestOptions): Promise<ClientPointSummary>;
  listMyLogs(query?: ListMyPointLogsQuery, options?: RequestOptions): Promise<ClientPointLogPage>;
}

/** 创建客户端个人实时积分汇总与年度流水查询模块。 */
export function createPointModule(
  request: <T>(path: string, opts?: InternalRequestOptions) => Promise<T>,
): PointModule {
  return Object.freeze<PointModule>({
    getMine: (options = {}) =>
      request<ClientPointSummary>('/api/v1/users/me/points', {
        ...options,
        method: 'GET',
        productScoped: true,
      }),
    listMyLogs: (query = {}, options = {}) =>
      request<ClientPointLogPage>(
        appendQuery('/api/v1/users/me/point-logs', {
          year: query.year,
          bizType: query.bizType,
          direction: query.direction,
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
