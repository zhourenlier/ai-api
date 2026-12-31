import { ADMIN_ROUTE_MANIFEST } from '../src/navigation/admin-route-manifest';
import { shallowMount } from '@vue/test-utils';
import { createPinia, setActivePinia } from 'pinia';
import { describe, expect, it, vi } from 'vitest';
import {
  ADMIN_ACTION_PERMISSIONS,
  ADMIN_NAVIGATION,
  ADMIN_ROUTE_PERMISSIONS,
  hasRequiredPermissions,
  visibleAdminNavigation,
} from '../src/navigation/admin-navigation';
import AdminLayout from '../src/layouts/AdminLayout.vue';
import { useAdminSessionStore } from '../src/modules/auth/session';
import { ADMIN_ROUTE_RECORDS } from '../src/router';

vi.mock('vue-router', async (importOriginal) => {
  const actual = await importOriginal<typeof import('vue-router')>();
  return {
    ...actual,
    useRoute: () => ({ path: '/dashboard' }),
    useRouter: () => ({ push: vi.fn(), replace: vi.fn() }),
  };
});

describe('Admin permission registry', () => {
  it('derives every route name, path, title, permission and component from the manifest', () => {
    const entries = Object.values(ADMIN_ROUTE_MANIFEST);
    expect(new Set(entries.map((entry) => entry.path)).size).toBe(entries.length);
    expect(new Set(entries.map((entry) => entry.name)).size).toBe(entries.length);
    for (const entry of entries) {
      const route = ADMIN_ROUTE_RECORDS.find((record) => record.name === entry.name);
      expect(route?.path).toBe(entry.path);
      expect(route?.meta?.title).toBe(entry.title);
      expect(route?.meta?.requiredPermissions).toBe(entry.meta?.requiredPermissions);
      expect(route && 'component' in route ? route.component : undefined).toBe(entry.component);
      expect(ADMIN_NAVIGATION.some((item) => item.key === entry.key)).toBe(Boolean(entry.menu));
    }
  });
  it('uses one read-permission source for navigation and route metadata', () => {
    const registeredPaths = new Map(
      ADMIN_ROUTE_RECORDS.map((route) => [route.path, route.meta?.requiredPermissions ?? []]),
    );

    for (const item of ADMIN_NAVIGATION) {
      expect(item.requiredPermissions).toBe(ADMIN_ROUTE_PERMISSIONS[item.key]);
      expect(registeredPaths.get(item.path)).toBe(item.requiredPermissions);
    }
  });

  it('keeps Dashboard authenticated-only and filters inaccessible menus', () => {
    expect(ADMIN_ROUTE_PERMISSIONS.dashboard).toEqual([]);
    expect(ADMIN_ROUTE_PERMISSIONS.securityCenter).toEqual([]);
    expect(visibleAdminNavigation([]).map((item) => item.key)).toEqual([
      'dashboard',
      'securityCenter',
    ]);
    expect(
      visibleAdminNavigation(['system.admin.read', 'system.audit-log.read']).map(
        (item) => item.key,
      ),
    ).toEqual(['dashboard', 'admins', 'securityCenter', 'operationLogs', 'loginLogs']);
  });

  it('requires every permission in a rule', () => {
    expect(hasRequiredPermissions(['read', 'write'], ['read', 'write'])).toBe(true);
    expect(hasRequiredPermissions(['read'], ['read', 'write'])).toBe(false);
    expect(hasRequiredPermissions([], [])).toBe(true);
  });

  it('locks auxiliary catalog permissions into create and edit actions', () => {
    expect(ADMIN_ACTION_PERMISSIONS.createAdmin).toEqual([
      'system.admin.create',
      'system.admin-group.read',
    ]);
    expect(ADMIN_ACTION_PERMISSIONS.updateAdmin).toEqual([
      'system.admin.update',
      'system.admin-group.read',
    ]);
    expect(ADMIN_ACTION_PERMISSIONS.createAdminGroup).toEqual([
      'system.admin-group.create',
      'system.permission.read',
    ]);
    expect(ADMIN_ACTION_PERMISSIONS.updateAdminGroup).toEqual([
      'system.admin-group.update',
      'system.permission.read',
    ]);
  });

  it('keeps destructive and password actions independently authorized', () => {
    expect(ADMIN_ACTION_PERMISSIONS.resetAdminPassword).toEqual(['system.admin.update']);
    expect(ADMIN_ACTION_PERMISSIONS.deleteAdmin).toEqual(['system.admin.delete']);
    expect(ADMIN_ACTION_PERMISSIONS.deleteAdminGroup).toEqual(['system.admin-group.delete']);
  });
});

describe('Admin navigation presentation', () => {
  it('renders each expanded menu title exactly once', () => {
    const pinia = createPinia();
    setActivePinia(pinia);
    useAdminSessionStore().establish('token', {
      id: 1,
      username: 'operator',
      displayName: 'Operator',
      permissions: [],
    });

    const wrapper = shallowMount(AdminLayout, {
      props: { title: '工作台' },
      global: {
        plugins: [pinia],
        stubs: {
          ElAside: { template: '<aside><slot /></aside>' },
          ElBreadcrumb: { template: '<div><slot /></div>' },
          ElBreadcrumbItem: { template: '<span><slot /></span>' },
          ElButton: { template: '<button><slot /></button>' },
          ElContainer: { template: '<div><slot /></div>' },
          ElDropdown: { template: '<div><slot /><slot name="dropdown" /></div>' },
          ElDropdownItem: { template: '<div><slot /></div>' },
          ElDropdownMenu: { template: '<div><slot /></div>' },
          ElHeader: { template: '<header><slot /></header>' },
          ElIcon: { template: '<i><slot /></i>' },
          ElMain: { template: '<main><slot /></main>' },
          ElMenu: { template: '<ul><slot /></ul>' },
          ElMenuItem: {
            props: ['index'],
            template: '<li data-testid="menu-item"><slot /><slot name="title" /></li>',
          },
          ElTooltip: { template: '<span><slot /></span>' },
        },
      },
    });

    const items = wrapper.findAll('[data-testid="menu-item"]');
    expect(items).toHaveLength(2);
    expect(items.map((item) => item.text())).toEqual(['工作台', '账号安全']);
  });
});
