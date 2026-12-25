import type { Component } from 'vue';
import { UserFilled } from '@element-plus/icons-vue';
import {
  ADMIN_ROUTE_MANIFEST,
  type AdminRouteKey as ManifestRouteKey,
} from './admin-route-manifest';

export type AdminRouteKey = Exclude<ManifestRouteKey, 'login' | 'forbidden' | 'notFound'>;

export interface AdminNavigationItem {
  key: AdminRouteKey;
  title: string;
  path: string;
  group: '产品' | '套餐' | '审计' | '系统';
  icon: Component;
  requiredPermissions: readonly string[];
}

const menuRoutes = Object.values(ADMIN_ROUTE_MANIFEST).filter((route) => route.menu);

export const ADMIN_ROUTE_PERMISSIONS = Object.fromEntries(
  menuRoutes.map((route) => [route.key, route.meta?.requiredPermissions ?? []]),
) as Record<AdminRouteKey, readonly string[]>;

export const ADMIN_NAVIGATION: readonly AdminNavigationItem[] = menuRoutes.map((route) => ({
  key: route.key as AdminRouteKey,
  title: route.title,
  path: route.path,
  group: route.menu!.group,
  icon: route.menu!.icon,
  requiredPermissions: route.meta?.requiredPermissions ?? [],
}));

export const ADMIN_NAVIGATION_GROUPS = ['产品', '套餐', '系统', '审计'] as const;

export function hasRequiredPermissions(
  availablePermissions: readonly string[],
  requiredPermissions: readonly string[],
) {
  return requiredPermissions.every((permission) => availablePermissions.includes(permission));
}

export function visibleAdminNavigation(availablePermissions: readonly string[]) {
  return ADMIN_NAVIGATION.filter((item) =>
    hasRequiredPermissions(availablePermissions, item.requiredPermissions),
  );
}

export const ADMIN_ACTION_PERMISSIONS = {
  createAdmin: ['system.admin.create', 'system.admin-group.read'],
  updateAdmin: ['system.admin.update', 'system.admin-group.read'],
  resetAdminPassword: ['system.admin.update'],
  deleteAdmin: ['system.admin.delete'],
  createAdminGroup: ['system.admin-group.create', 'system.permission.read'],
  updateAdminGroup: ['system.admin-group.update', 'system.permission.read'],
  deleteAdminGroup: ['system.admin-group.delete'],
} as const;

export const ADMIN_ACCOUNT_ICON = UserFilled;
