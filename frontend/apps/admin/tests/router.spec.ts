import { createPinia, setActivePinia } from 'pinia';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { AdminClient, Principal } from '../packages/api-client/src';
import { useAdminSessionStore } from '../src/modules/auth/session';
import { createAdminRouter, resolveAdminRouteAccess } from '../src/router';

vi.mock('vue-router', async (importOriginal) => {
  const actual = await importOriginal<typeof import('vue-router')>();
  return { ...actual, createWebHistory: actual.createMemoryHistory };
});

vi.mock('../src/modules/system/AdminsPage.vue', () => ({
  default: { template: '<div />' },
}));

function createMemoryStorage(): Storage {
  const values = new Map<string, string>();
  return {
    get length() {
      return values.size;
    },
    clear: () => values.clear(),
    getItem: (key) => values.get(key) ?? null,
    key: (index) => [...values.keys()][index] ?? null,
    removeItem: (key) => {
      values.delete(key);
    },
    setItem: (key, value) => {
      values.set(key, String(value));
    },
  };
}

function principal(permissions: string[] = []): Principal {
  return {
    id: 1,
    username: 'operator',
    displayName: 'Operator',
    permissions,
  };
}

function clientWithMe(me: AdminClient['me']): AdminClient {
  return {
    me,
  } as AdminClient;
}

beforeEach(() => {
  Object.defineProperty(window, 'localStorage', {
    configurable: true,
    value: createMemoryStorage(),
  });
  window.history.replaceState({}, '', '/');
  setActivePinia(createPinia());
});

describe('Admin router guards', () => {
  it('redirects a guest to login and preserves the intended path', async () => {
    const session = useAdminSessionStore();
    const router = createAdminRouter(session);

    await router.push('/admins');

    expect(router.currentRoute.value.name).toBe('login');
    expect(router.currentRoute.value.query.redirect).toBe('/admins');
  });

  it('restores a stored session before entering protected content', async () => {
    window.localStorage.setItem('admin_access_token', 'stored-token');
    setActivePinia(createPinia());
    const me = vi.fn<AdminClient['me']>().mockResolvedValue(principal(['system.admin.read']));
    const session = useAdminSessionStore();
    session.configureClient(clientWithMe(me));
    const router = createAdminRouter(session);

    await router.push('/admins');

    expect(me).toHaveBeenCalledOnce();
    expect(session.status).toBe('authenticated');
    expect(router.currentRoute.value.name).toBe('admins');
  });

  it('routes an authenticated but unauthorized user to 403', async () => {
    const session = useAdminSessionStore();
    session.establish('token', principal([]));
    const router = createAdminRouter(session);

    await router.push('/admins');

    expect(router.currentRoute.value.name).toBe('forbidden');
  });

  it('allows a route when every read permission is present', async () => {
    const session = useAdminSessionStore();
    session.establish('token', principal(['system.admin-group.read']));
    const router = createAdminRouter(session);

    await router.push('/groups');

    expect(router.currentRoute.value.name).toBe('groups');
  });

  it('returns an authenticated login visit to a safe intended route', async () => {
    const session = useAdminSessionStore();
    session.establish('token', principal(['system.admin-group.read']));
    const router = createAdminRouter(session);

    await router.push({ path: '/login', query: { redirect: '/groups' } });

    expect(router.currentRoute.value.name).toBe('groups');
  });

  it('rejects protocol-relative login redirects', async () => {
    const session = useAdminSessionStore();
    session.establish('token', principal([]));
    const router = createAdminRouter(session);

    await router.push({ path: '/login', query: { redirect: '//example.test/escape' } });

    expect(router.currentRoute.value.name).toBe('dashboard');
  });

  it('routes unknown protected paths to the authenticated 404 page', async () => {
    const session = useAdminSessionStore();
    session.establish('token', principal([]));
    const router = createAdminRouter(session);

    await router.push('/missing-page');

    expect(router.currentRoute.value.name).toBe('notFound');
  });

  it('rechecks route permissions after a recovery error succeeds', async () => {
    window.localStorage.setItem('admin_access_token', 'stored-token');
    setActivePinia(createPinia());
    const recoveryError = new Error('offline');
    const me = vi
      .fn<AdminClient['me']>()
      .mockRejectedValueOnce(recoveryError)
      .mockResolvedValueOnce(principal([]));
    const session = useAdminSessionStore();
    session.configureClient(clientWithMe(me));
    const router = createAdminRouter(session);

    await router.push('/admins');
    expect(router.currentRoute.value.name).toBe('admins');
    expect(session.status).toBe('recovery-error');

    await session.retryRecovery();
    const redirect = resolveAdminRouteAccess(
      session,
      router.currentRoute.value.meta.requiredPermissions ?? [],
    );
    if (redirect) await router.replace(redirect);

    expect(session.status).toBe('authenticated');
    expect(router.currentRoute.value.name).toBe('forbidden');
  });

  it('passes a non-root deployment base to web history', () => {
    const session = useAdminSessionStore();

    const router = createAdminRouter(session, '/admin-console/');

    expect(router.options.history.base).toBe('/admin-console');
  });
});
