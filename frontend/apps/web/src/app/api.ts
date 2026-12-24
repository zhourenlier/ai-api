/**
 * 模块说明：用户端 Web 联调沙盒 SDK 装配入口，仅负责注入运行时地址、动态产品上下文与全局维护/会话回调。
 */
import { ref } from 'vue';
import {
  createBrowserPlatform,
  createWebSdk,
  type MaintenanceBannerInfo,
  type SessionInvalidReason,
} from '@project/api-client';
import { getActiveProductKey, onProductKeyChanged } from '../shared/product/product-context';

/** 包含目标产品标识的全局维护公告状态。 */
export interface ActiveMaintenanceState extends MaintenanceBannerInfo {
  productKey: string;
}

/** 当前产品收到 503 SERVICE_MAINTENANCE 响应后的全局维护公告状态。 */
export const activeMaintenance = ref<ActiveMaintenanceState | null>(null);

/** 最近一次成功响应的服务端 requestId，供健康面板与联调沙盒展示。 */
export const lastResponseRequestId = ref<string | null>(null);

/** 最近一次会话失效原因（被挤下线/吊销/过期），供界面提示。 */
export const lastSessionInvalidReason = ref<SessionInvalidReason | null>(null);

/** 清除当前维护公告状态以允许用户重新尝试访问。 */
export function clearMaintenanceState(): void {
  activeMaintenance.value = null;
}

onProductKeyChanged((nextKey) => {
  if (activeMaintenance.value && activeMaintenance.value.productKey !== nextKey) {
    activeMaintenance.value = null;
  }
  void webSdk.session.hydrate(nextKey);
});

/** 创建绑定当前多子产品上下文的 Web SDK 实例。 */
export function createWebApi(
  baseUrl = import.meta.env.VITE_API_BASE_URL ?? 'http://localhost:8000',
  productKeyOverride?: string,
) {
  return createWebSdk({
    baseUrl,
    productKey: productKeyOverride?.trim() || undefined,
    getProductKey: productKeyOverride ? undefined : getActiveProductKey,
    platform: createBrowserPlatform(),
    onMaintenance: (info, context) => {
      activeMaintenance.value = {
        ...info,
        productKey: context?.productKey || getActiveProductKey(),
      };
    },
    onResponse: (meta) => {
      lastResponseRequestId.value = meta.requestId;
    },
    onSessionInvalid: (reason) => {
      lastSessionInvalidReason.value = reason;
    },
  });
}

export const webSdk = createWebApi();
