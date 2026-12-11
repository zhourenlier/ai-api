import { createRouter, createWebHistory } from 'vue-router';
import type { AdminSessionStore } from '../modules/auth/session';
import { ADMIN_ROUTE_RECORDS } from './routes';
import { installAdminGuards } from './guards';
export { ADMIN_ROUTE_RECORDS } from './routes';
export { resolveAdminRouteAccess } from './access';

export function createAdminRouter(session: AdminSessionStore, base = import.meta.env.BASE_URL) {
  const router = createRouter({ history: createWebHistory(base), routes: ADMIN_ROUTE_RECORDS });
  installAdminGuards(router, session);
  return router;
}
