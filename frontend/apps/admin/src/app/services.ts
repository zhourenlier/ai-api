import { inject, type InjectionKey } from 'vue';
import type { Pinia } from 'pinia';
import { createAdminClient, type AdminClient } from '@project/api-client';
import { useAdminSessionStore } from '../modules/auth/session';

export const ADMIN_API_KEY: InjectionKey<AdminClient> = Symbol('admin-api-client');

/**
 * 装配 Admin 私有客户端与会话状态；Token 读取和 401 失效处理只由当前 Pinia 会话实例负责。
 */
export function createAdminServices(pinia: Pinia) {
  const session = useAdminSessionStore(pinia);
  const api = createAdminClient({
    baseUrl: import.meta.env.VITE_API_BASE_URL?.trim() || 'http://localhost:8001',
    getAccessToken: () => session.accessToken || undefined,
    onUnauthorized: () => session.markUnauthorized(),
  });
  session.configureClient(api);
  return { api, session };
}

export function useAdminApi() {
  const api = inject(ADMIN_API_KEY);
  if (!api) throw new Error('Admin API Client 尚未注入应用。');
  return api;
}
