/**
 * 模块说明：用户端 Web 联调沙盒 API 客户端装配、设备码管理与按产品绑定的 503 维护态状态。
 */
import { ref } from 'vue';
import { createPublicClient, type MaintenanceBannerInfo } from '@project/api-client';
import {
  getActiveProductAccessToken,
  getActiveProductKey,
  onProductKeyChanged,
} from '../shared/product/product-context';

/** 包含目标产品标识的全局维护公告状态。 */
export interface ActiveMaintenanceState extends MaintenanceBannerInfo {
  productKey: string;
}

/** 当前产品收到 503 SERVICE_MAINTENANCE 响应后的全局维护公告状态。 */
export const activeMaintenance = ref<ActiveMaintenanceState | null>(null);

/** 清除当前维护公告状态以允许用户重新尝试访问。 */
export function clearMaintenanceState(): void {
  activeMaintenance.value = null;
}

// 切换子产品时自动解除上一个产品的 503 维护遮罩，保证无缝切换体验
onProductKeyChanged((nextKey) => {
  if (activeMaintenance.value && activeMaintenance.value.productKey !== nextKey) {
    activeMaintenance.value = null;
  }
});

const DEVICE_CODE_STORAGE_KEY = 'project_web_device_code';
let fallbackDeviceCode = '';

/** 生成新的浏览器联调设备码字符串。 */
function buildDeviceCode(): string {
  return typeof globalThis.crypto?.randomUUID === 'function'
    ? `web-${globalThis.crypto.randomUUID()}`
    : `web-${Date.now()}-${Math.random().toString(16).slice(2)}`;
}

/** 读取或生成当前浏览器实例的持久化设备码，供所有客户端业务接口写入 X-Device-Code 请求头。 */
export function getOrCreateDeviceCode(): string {
  try {
    const existing = globalThis.localStorage?.getItem(DEVICE_CODE_STORAGE_KEY)?.trim();
    if (existing) {
      return existing;
    }
    const generated = buildDeviceCode();
    globalThis.localStorage?.setItem(DEVICE_CODE_STORAGE_KEY, generated);
    return generated;
  } catch {
    if (!fallbackDeviceCode) {
      fallbackDeviceCode = buildDeviceCode();
    }
    return fallbackDeviceCode;
  }
}

/** 主动生成并持久化新的 X-Device-Code，便于本地联调测试新设备 UV 统计。 */
export function regenerateDeviceCode(): string {
  const generated = buildDeviceCode();
  fallbackDeviceCode = generated;
  try {
    globalThis.localStorage?.setItem(DEVICE_CODE_STORAGE_KEY, generated);
  } catch {
    // 忽略不可写存储
  }
  return generated;
}

/** 创建动态绑定当前子产品 X-Product-Key、按产品隔离 Token 与 X-Device-Code 的 API Client。 */
export function createWebApi(
  baseUrl = import.meta.env.VITE_API_BASE_URL ?? 'http://localhost:8000',
  productKeyOverride?: string,
) {
  return createPublicClient({
    baseUrl,
    productKey: productKeyOverride?.trim() || undefined,
    getProductKey: productKeyOverride ? undefined : getActiveProductKey,
    getDeviceCode: getOrCreateDeviceCode,
    getAccessToken: getActiveProductAccessToken,
    onMaintenance: (info, context) => {
      activeMaintenance.value = {
        ...info,
        productKey: context?.productKey || getActiveProductKey(),
      };
    },
  });
}

export const publicApi = createWebApi();
