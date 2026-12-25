/**
 * 模块说明：Web 客户端 SDK 套餐查询模块（按套餐类型获取启用态列表与唯一套餐详情，免强制登录）。
 */
import type { InternalRequestOptions } from '../core/transport';
import type { ClientPlan, ClientPlanListData, PlanType, RequestOptions } from '../types';

export interface PlanModule {
  list(type: PlanType, options?: RequestOptions): Promise<ClientPlan[]>;
  get(id: number, options?: RequestOptions): Promise<ClientPlan>;
}

/** 创建客户端套餐列表与唯一详情查询模块。 */
export function createPlanModule(
  request: <T>(path: string, opts?: InternalRequestOptions) => Promise<T>,
): PlanModule {
  return Object.freeze<PlanModule>({
    list: async (type, options = {}) => {
      const data = await request<ClientPlanListData>(`/api/v1/plans?type=${type}`, {
        ...options,
        method: 'GET',
        productScoped: true,
      });
      return data.items;
    },
    get: (id, options = {}) =>
      request<ClientPlan>(`/api/v1/plans/${id}`, {
        ...options,
        method: 'GET',
        productScoped: true,
      }),
  });
}
