/**
 * 模块说明：Admin SDK 推广渠道统计与聚合批量只读查询模块。
 */
import type {
  AdminClient,
  BatchQueryData,
  Source,
  SourceDailyStatItem,
  SourceEventLogPage,
  SourcePage,
} from '../types';
import { appendQuery } from './query';
import type { AdminRequestFn } from './system';

export type AdminAnalyticsMethods = Pick<
  AdminClient,
  | 'listSources'
  | 'createSource'
  | 'deleteSource'
  | 'listSourceDailyStats'
  | 'listSourceEventLogs'
  | 'batchQuery'
>;

/** 构建管理端推广渠道、日汇总、事件轨迹与批量查询接口集。 */
export function createAdminAnalyticsModule(request: AdminRequestFn): AdminAnalyticsMethods {
  return {
    listSources: (query = {}, opts) =>
      request<SourcePage>(appendQuery('/admin/v1/sources', query), {
        ...opts,
        authenticated: true,
        productScoped: true,
      }),
    createSource: (input, opts) =>
      request<Source>('/admin/v1/sources', {
        ...opts,
        method: 'POST',
        body: input,
        authenticated: true,
        productScoped: true,
      }),
    deleteSource: (id, opts) =>
      request<Record<string, never>>(`/admin/v1/sources/${id}`, {
        ...opts,
        method: 'DELETE',
        authenticated: true,
        productScoped: true,
      }),
    listSourceDailyStats: (query = {}, opts) =>
      request<{ items: SourceDailyStatItem[] }>(
        appendQuery('/admin/v1/source-stats/daily', query),
        { ...opts, authenticated: true, productScoped: true },
      ).then((d) => d.items),
    listSourceEventLogs: (query = {}, opts) =>
      request<SourceEventLogPage>(appendQuery('/admin/v1/source-events', query), {
        ...opts,
        authenticated: true,
        productScoped: true,
      }),
    batchQuery: (input, opts) =>
      request<BatchQueryData>('/admin/v1/batch/query', {
        ...opts,
        method: 'POST',
        body: input,
        authenticated: true,
      }),
  };
}
