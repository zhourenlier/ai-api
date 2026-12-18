/**
 * 模块说明：用户端 Web API 客户端装配与全局单产品维护态响应式状态管理。
 */
import { ref } from 'vue';
import { createPublicClient, type MaintenanceBannerInfo } from '@project/api-client';

/** 当前产品收到 503 SERVICE_MAINTENANCE 响应后的全局维护公告状态。 */
export const activeMaintenance = ref<MaintenanceBannerInfo | null>(null);

/** 清除当前维护公告状态以允许用户重新尝试访问。 */
export function clearMaintenanceState() {
  activeMaintenance.value = null;
}

const DEVICE_CODE_STORAGE_KEY = 'project_web_device_code';
let fallbackDeviceCode = '';

/** 读取或生成当前浏览器实例的持久化设备码，供所有客户端业务接口写入 X-Device-Code 请求头。 */
export function getOrCreateDeviceCode(): string {
  try {
    const existing = globalThis.localStorage?.getItem(DEVICE_CODE_STORAGE_KEY)?.trim();
    if (existing) {
      return existing;
    }
    const generated =
      typeof globalThis.crypto?.randomUUID === 'function'
        ? `web-${globalThis.crypto.randomUUID()}`
        : `web-${Date.now()}-${Math.random().toString(16).slice(2)}`;
    globalThis.localStorage?.setItem(DEVICE_CODE_STORAGE_KEY, generated);
    return generated;
  } catch {
    if (!fallbackDeviceCode) {
      fallbackDeviceCode = `web-${Date.now()}-${Math.random().toString(16).slice(2)}`;
    }
    return fallbackDeviceCode;
  }
}

/** 创建绑定目标产品 X-Product-Key、全局 X-Device-Code 与 503 维护拦截回调的用户端 API Client。 */
export function createWebApi(
  baseUrl = import.meta.env.VITE_API_BASE_URL ?? 'http://localhost:8000',
  productKey = import.meta.env.VITE_PRODUCT_KEY ?? '',
) {
  return createPublicClient({
    baseUrl,
    productKey: productKey.trim() || undefined,
    getDeviceCode: getOrCreateDeviceCode,
    onMaintenance: (info) => {
      activeMaintenance.value = info;
    },
  });
}

export const publicApi = createWebApi();
