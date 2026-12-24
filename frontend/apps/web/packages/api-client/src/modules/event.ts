/**
 * 模块说明：Web 客户端 SDK 推广事件上报模块。
 */
import type { InternalRequestOptions } from '../core/transport';
import type { RequestOptions, SourceEventReportData, SourceEventReportInput } from '../types';

export interface EventModule {
  report(input: SourceEventReportInput, options?: RequestOptions): Promise<SourceEventReportData>;
}

/** 创建推广渠道闭环事件上报模块。 */
export function createEventModule(
  request: <T>(path: string, opts?: InternalRequestOptions) => Promise<T>,
): EventModule {
  return Object.freeze<EventModule>({
    report: (input, options = {}) =>
      request<SourceEventReportData>('/api/v1/events/report', {
        ...options,
        method: 'POST',
        body: input,
        productScoped: true,
      }),
  });
}
