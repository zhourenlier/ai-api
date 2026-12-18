/**
 * 模块说明：管理端私有 API Client 与 Pinia 会话/产品上下文装配入口。
 */
import { inject, type InjectionKey } from 'vue';
import type { Pinia } from 'pinia';
import { createAdminClient, type AdminClient } from '@project/api-client';
import { useAdminSessionStore } from '../modules/auth/session';
import { useAdminProductStore } from '../modules/product/product-store';

export const ADMIN_API_KEY: InjectionKey<AdminClient> = Symbol('admin-api-client');

/**
 * 装配 Admin 私有客户端、会话状态与产品上下文；自动注入 Bearer Token 与 X-Product-Key。
 */
export function createAdminServices(pinia: Pinia) {
  const session = useAdminSessionStore(pinia);
  const productStore = useAdminProductStore(pinia);
  const api = createAdminClient({
    baseUrl: import.meta.env.VITE_API_BASE_URL?.trim() || 'http://localhost:8001',
    getAccessToken: () => session.accessToken || undefined,
    getProductKey: () => productStore.currentProductKey || undefined,
    onUnauthorized: () => session.markUnauthorized(),
  });
  session.configureClient(api);
  return { api, session, productStore };
}

/** 从 Vue 依赖注入上下文获取当前管理端 API Client 实例。 */
export function useAdminApi() {
  const api = inject(ADMIN_API_KEY);
  if (!api) throw new Error('Admin API Client 尚未注入应用。');
  return api;
}
