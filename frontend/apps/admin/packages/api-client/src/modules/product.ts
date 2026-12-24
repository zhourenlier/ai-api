/**
 * 模块说明：Admin SDK 平台产品与单产品维护通知模块。
 */
import type {
  AdminClient,
  MaintenanceNotice,
  MaintenanceNoticePage,
  Product,
  ProductOption,
  ProductPage,
} from '../types';
import { appendQuery } from './query';
import type { AdminRequestFn } from './system';

export type AdminProductMethods = Pick<
  AdminClient,
  | 'listProducts'
  | 'listProductOptions'
  | 'getProduct'
  | 'createProduct'
  | 'updateProduct'
  | 'provisionProduct'
  | 'listMaintenanceNotices'
  | 'createMaintenanceNotice'
  | 'updateMaintenanceNotice'
  | 'deleteMaintenanceNotice'
>;

/** 构建管理端产品元数据与单产品维护通知接口集。 */
export function createAdminProductModule(request: AdminRequestFn): AdminProductMethods {
  return {
    listProducts: (query = {}, opts) =>
      request<ProductPage>(appendQuery('/admin/v1/products', query), {
        ...opts,
        authenticated: true,
      }),
    listProductOptions: (opts) =>
      request<{ items: ProductOption[] }>('/admin/v1/products/options', {
        ...opts,
        authenticated: true,
      }).then((d) => d.items),
    getProduct: (id, opts) =>
      request<Product>(`/admin/v1/products/${id}`, { ...opts, authenticated: true }),
    createProduct: (input, opts) =>
      request<Product>('/admin/v1/products', {
        ...opts,
        method: 'POST',
        body: input,
        authenticated: true,
      }),
    updateProduct: (id, input, opts) =>
      request<Product>(`/admin/v1/products/${id}`, {
        ...opts,
        method: 'PATCH',
        body: input,
        authenticated: true,
      }),
    provisionProduct: (id, opts) =>
      request<Product>(`/admin/v1/products/${id}/provision`, {
        ...opts,
        method: 'POST',
        authenticated: true,
      }),
    listMaintenanceNotices: (query = {}, opts) =>
      request<MaintenanceNoticePage>(appendQuery('/admin/v1/maintenance-notices', query), {
        ...opts,
        authenticated: true,
      }),
    createMaintenanceNotice: (input, opts) =>
      request<MaintenanceNotice>('/admin/v1/maintenance-notices', {
        ...opts,
        method: 'POST',
        body: input,
        authenticated: true,
      }),
    updateMaintenanceNotice: (id, input, opts) =>
      request<MaintenanceNotice>(`/admin/v1/maintenance-notices/${id}`, {
        ...opts,
        method: 'PATCH',
        body: input,
        authenticated: true,
      }),
    deleteMaintenanceNotice: (id, opts) =>
      request<Record<string, never>>(`/admin/v1/maintenance-notices/${id}`, {
        ...opts,
        method: 'DELETE',
        authenticated: true,
      }),
  };
}
