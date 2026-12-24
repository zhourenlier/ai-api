/**
 * 模块说明：Web 客户端 SDK 系统基础模块（健康检查与聚合只读查询）。
 */
import type { InternalRequestOptions } from '../core/transport';
import type { BatchQueryData, BatchQueryInput, HealthData, RequestOptions } from '../types';

export interface SystemModule {
  health(options?: RequestOptions): Promise<HealthData>;
  batch(input: BatchQueryInput, options?: RequestOptions): Promise<BatchQueryData>;
}

/** 创建系统健康检查与聚合查询模块。 */
export function createSystemModule(
  request: <T>(path: string, opts?: InternalRequestOptions) => Promise<T>,
): SystemModule {
  return Object.freeze<SystemModule>({
    health: (options = {}) =>
      request<HealthData>('/api/v1/health', {
        ...options,
        method: 'GET',
        productScoped: false,
      }),
    batch: (input, options = {}) =>
      request<BatchQueryData>('/api/v1/batch/query', {
        ...options,
        method: 'POST',
        body: input,
        productScoped: true,
      }),
  });
}
