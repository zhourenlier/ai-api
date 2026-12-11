import type { RouteRecordRaw } from 'vue-router';
import { ADMIN_ROUTE_MANIFEST } from '../navigation/admin-route-manifest';

declare module 'vue-router' {
  interface RouteMeta {
    public?: boolean;
    requiredPermissions?: readonly string[];
    requiresAuth?: boolean;
    title?: string;
  }
}

export const ADMIN_ROUTE_RECORDS: RouteRecordRaw[] = [
  { path: '/', redirect: ADMIN_ROUTE_MANIFEST.dashboard.path },
  ...Object.values(ADMIN_ROUTE_MANIFEST).map((definition) => ({
    path: definition.path,
    name: definition.name,
    component: definition.component,
    meta: { ...definition.meta, title: definition.title },
  })),
];
