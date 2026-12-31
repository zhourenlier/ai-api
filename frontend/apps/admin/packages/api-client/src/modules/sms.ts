/**
 * 模块说明：Admin SDK 短信记录与产品级短信签名/模板覆盖配置模块。
 */
import type { AdminClient, AdminProductSmsSettingDetail, AdminSmsLogPage } from '../types';
import { appendQuery } from './query';
import type { AdminRequestFn } from './system';

export type AdminSmsMethods = Pick<
  AdminClient,
  'listSmsLogs' | 'getProductSmsSetting' | 'updateProductSmsSetting'
>;

/** 构建管理端脱敏短信发送记录查询与产品级短信签名/模板覆盖设置接口集。 */
export function createAdminSmsModule(request: AdminRequestFn): AdminSmsMethods {
  return {
    listSmsLogs: (query = {}, opts) =>
      request<AdminSmsLogPage>(appendQuery('/admin/v1/sms-logs', query), {
        ...opts,
        authenticated: true,
        productScoped: true,
      }),
    getProductSmsSetting: (opts) =>
      request<AdminProductSmsSettingDetail>('/admin/v1/product-settings/sms', {
        ...opts,
        authenticated: true,
        productScoped: true,
      }),
    updateProductSmsSetting: (input, opts) =>
      request<AdminProductSmsSettingDetail>('/admin/v1/product-settings/sms', {
        ...opts,
        method: 'PATCH',
        body: input,
        authenticated: true,
        productScoped: true,
      }),
  };
}
