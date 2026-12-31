/**
 * 模块说明：Admin SDK 经营数据大盘模块（平台全局大盘与单产品经营大盘只读查询）。
 */
import type {
  AdminClient,
  AdminPlatformDashboard,
  AdminProductDashboard,
  ClientRequestOptions,
} from '../types';
import { appendQuery } from './query';

export type AdminRequestFn = <T>(path: string, options?: ClientRequestOptions) => Promise<T>;

export type AdminDashboardMethods = Pick<
  AdminClient,
  'getPlatformDashboard' | 'getProductDashboard'
>;

/** 构建管理端平台全局与单产品经营大盘只读接口集。 */
export function createAdminDashboardModule(request: AdminRequestFn): AdminDashboardMethods {
  return {
    getPlatformDashboard: (query = {}, opts) =>
      request<AdminPlatformDashboard>(appendQuery('/admin/v1/dashboard/platform', query), {
        ...opts,
        authenticated: true,
      }),
    getProductDashboard: (query = {}, opts) =>
      request<AdminProductDashboard>(appendQuery('/admin/v1/dashboard/product', query), {
        ...opts,
        authenticated: true,
        productScoped: true,
      }),
  };
}
