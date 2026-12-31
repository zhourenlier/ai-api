import { createPinia, setActivePinia } from 'pinia';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ApiError, type AdminClient, type Principal } from '../packages/api-client/src';
import { useAdminSessionStore } from '../src/modules/auth/session';

const principal: Principal = {
  id: 9,
  username: 'operator',
  displayName: 'Operator',
  permissions: ['system.admin.read', 'system.admin.update'],
};

function clientMock(overrides: Partial<AdminClient> = {}): AdminClient {
  return {
    getHealth: vi.fn(),
    login: vi.fn(),
    loginTotp: vi.fn(),
    logout: vi.fn(),
    me: vi.fn(),
    getMySecurity: vi.fn(),
    changeMyPassword: vi.fn(),
    setupMyTotp: vi.fn(),
    enableMyTotp: vi.fn(),
    disableMyTotp: vi.fn(),
    listPermissions: vi.fn(),
    listAdmins: vi.fn(),
    createAdmin: vi.fn(),
    updateAdmin: vi.fn(),
    deleteAdmin: vi.fn(),
    resetAdminPassword: vi.fn(),
    resetAdminTotp: vi.fn(),
    unlockAdmin: vi.fn(),
    listAdminGroups: vi.fn(),
    createAdminGroup: vi.fn(),
    updateAdminGroup: vi.fn(),
    deleteAdminGroup: vi.fn(),
    listOperationLogs: vi.fn(),
    getOperationLog: vi.fn(),
    listLoginLogs: vi.fn(),
    listProducts: vi.fn(),
    listProductOptions: vi.fn(),
    getProduct: vi.fn(),
    createProduct: vi.fn(),
    updateProduct: vi.fn(),
    provisionProduct: vi.fn(),
    listMaintenanceNotices: vi.fn(),
    createMaintenanceNotice: vi.fn(),
    updateMaintenanceNotice: vi.fn(),
    deleteMaintenanceNotice: vi.fn(),
    listProductUsers: vi.fn(),
    createProductUser: vi.fn(),
    getProductUser: vi.fn(),
    updateProductUser: vi.fn(),
    resetProductUserPassword: vi.fn(),
    cancelProductUser: vi.fn(),
    listProductUserOperationLogs: vi.fn(),
    listProductUserSessions: vi.fn(),
    revokeProductUserSessions: vi.fn(),
    getProductAuthSetting: vi.fn(),
    updateProductAuthSetting: vi.fn(),
    listSources: vi.fn(),
    createSource: vi.fn(),
    deleteSource: vi.fn(),
    listSourceDailyStats: vi.fn(),
    listSourceEventLogs: vi.fn(),
    batchQuery: vi.fn(),
    encryptCryptoPayload: vi.fn(),
    decryptCryptoPayload: vi.fn(),
    listOAuthSubjects: vi.fn(),
    createOAuthSubject: vi.fn(),
    updateOAuthSubject: vi.fn(),
    deleteOAuthSubject: vi.fn(),
    listOAuthApps: vi.fn(),
    listOAuthAppOptions: vi.fn(),
    createOAuthApp: vi.fn(),
    updateOAuthApp: vi.fn(),
    deleteOAuthApp: vi.fn(),
    getProductOAuthSetting: vi.fn(),
    updateProductOAuthSetting: vi.fn(),
    listMembershipPlans: vi.fn(),
    getMembershipPlan: vi.fn(),
    createMembershipPlan: vi.fn(),
    updateMembershipPlan: vi.fn(),
    deleteMembershipPlan: vi.fn(),
    listPointsPlans: vi.fn(),
    getPointsPlan: vi.fn(),
    createPointsPlan: vi.fn(),
    updatePointsPlan: vi.fn(),
    deletePointsPlan: vi.fn(),
    listCoupons: vi.fn(),
    getCoupon: vi.fn(),
    createCoupon: vi.fn(),
    updateCoupon: vi.fn(),
    deleteCoupon: vi.fn(),
    grantCoupon: vi.fn(),
    listUserCoupons: vi.fn(),
    revokeUserCoupon: vi.fn(),
    listCouponUsages: vi.fn(),
    getUserMembership: vi.fn(),
    listMembershipGrants: vi.fn(),
    grantMembership: vi.fn(),
    revokeMembershipGrant: vi.fn(),
    listOrders: vi.fn(),
    getOrder: vi.fn(),
    listTempOrders: vi.fn(),
    refundOrder: vi.fn(),
    retryOrderFulfill: vi.fn(),
    syncTempOrderPay: vi.fn(),
    listOrderRefunds: vi.fn(),
    getPaymentCallbackSetting: vi.fn(),
    updatePaymentCallbackSetting: vi.fn(),
    listOrderCallbacks: vi.fn(),
    retryOrderCallback: vi.fn(),
    listPaymentAccounts: vi.fn(),
    listPaymentAccountOptions: vi.fn(),
    createPaymentAccount: vi.fn(),
    updatePaymentAccount: vi.fn(),
    deletePaymentAccount: vi.fn(),
    getProductPaymentChannels: vi.fn(),
    updateProductPaymentChannels: vi.fn(),
    getPointsSetting: vi.fn(),
    updatePointsSetting: vi.fn(),
    getUserPoints: vi.fn(),
    grantUserPoints: vi.fn(),
    deductUserPoints: vi.fn(),
    listPointOps: vi.fn(),
    requeuePointOp: vi.fn(),
    listPointLogs: vi.fn(),
    listSmsLogs: vi.fn(),
    getProductSmsSetting: vi.fn(),
    updateProductSmsSetting: vi.fn(),
    getPlatformDashboard: vi.fn(),
    getProductDashboard: vi.fn(),
    ...overrides,
  };
}

function deferred<T>() {
  let resolve!: (value: T | PromiseLike<T>) => void;
  const promise = new Promise<T>((nextResolve) => {
    resolve = nextResolve;
  });
  return { promise, resolve };
}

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

beforeEach(() => {
  Object.defineProperty(window, 'localStorage', {
    configurable: true,
    value: createMemoryStorage(),
  });
  window.localStorage.clear();
  setActivePinia(createPinia());
});

describe('Admin session store', () => {
  it('starts as guest without a stored token and does not call me', async () => {
    const me = vi.fn<AdminClient['me']>();
    const store = useAdminSessionStore();
    store.configureClient(clientMock({ me }));

    await store.restore();

    expect(store.status).toBe('guest');
    expect(store.accessToken).toBe('');
    expect(me).not.toHaveBeenCalled();
  });

  it('restores one authenticated session for concurrent callers', async () => {
    window.localStorage.setItem('admin_access_token', 'stored-token');
    setActivePinia(createPinia());
    const pending = deferred<Principal>();
    const me = vi.fn<AdminClient['me']>().mockReturnValue(pending.promise);
    const store = useAdminSessionStore();
    store.configureClient(clientMock({ me }));

    expect(store.status).toBe('unknown');
    const first = store.restore();
    const second = store.restore();
    expect(me).toHaveBeenCalledOnce();

    pending.resolve(principal);
    await Promise.all([first, second]);

    expect(store.status).toBe('authenticated');
    expect(store.principal).toEqual(principal);
    expect(store.accessToken).toBe('stored-token');
    expect(window.localStorage.getItem('admin_access_token')).toBe('stored-token');
  });

  it('does not revive a session invalidated while recovery is pending', async () => {
    window.localStorage.setItem('admin_access_token', 'stored-token');
    setActivePinia(createPinia());
    const pending = deferred<Principal>();
    const store = useAdminSessionStore();
    store.configureClient(
      clientMock({ me: vi.fn<AdminClient['me']>().mockReturnValue(pending.promise) }),
    );

    const recovery = store.restore();
    store.markUnauthorized();
    pending.resolve(principal);
    await recovery;

    expect(store.status).toBe('guest');
    expect(store.accessToken).toBe('');
    expect(store.principal).toBeNull();
    expect(window.localStorage.getItem('admin_access_token')).toBeNull();
  });

  it('clears an expired session only for a 401 response', async () => {
    window.localStorage.setItem('admin_access_token', 'expired-token');
    setActivePinia(createPinia());
    const error = new ApiError({
      message: 'expired',
      httpStatus: 401,
      code: 'UNAUTHORIZED',
      requestId: 'expired-request',
    });
    const store = useAdminSessionStore();
    store.configureClient(clientMock({ me: vi.fn<AdminClient['me']>().mockRejectedValue(error) }));

    await store.restore();

    expect(store.status).toBe('guest');
    expect(store.accessToken).toBe('');
    expect(store.principal).toBeNull();
    expect(window.localStorage.getItem('admin_access_token')).toBeNull();
  });

  it('does not let a pending restore overwrite a newer login', async () => {
    window.localStorage.setItem('admin_access_token', 'stored-token');
    setActivePinia(createPinia());
    const pending = deferred<Principal>();
    const loggedInPrincipal = { ...principal, id: 10, username: 'new-operator' };
    const store = useAdminSessionStore();
    store.configureClient(
      clientMock({
        me: vi.fn<AdminClient['me']>().mockReturnValue(pending.promise),
        login: vi.fn<AdminClient['login']>().mockResolvedValue({
          accessToken: 'issued-token',
          admin: loggedInPrincipal,
        }),
      }),
    );

    const restoration = store.restore();
    await store.login({ username: 'new-operator', password: 'valid-password' });
    pending.resolve(principal);
    await restoration;

    expect(store.status).toBe('authenticated');
    expect(store.accessToken).toBe('issued-token');
    expect(store.principal).toEqual(loggedInPrincipal);
    expect(window.localStorage.getItem('admin_access_token')).toBe('issued-token');
  });

  it('retains the token on a network recovery error and retries successfully', async () => {
    window.localStorage.setItem('admin_access_token', 'recoverable-token');
    setActivePinia(createPinia());
    const error = new ApiError({
      message: 'offline',
      httpStatus: 0,
      code: 'NETWORK_ERROR',
      requestId: 'network-request',
    });
    const me = vi
      .fn<AdminClient['me']>()
      .mockRejectedValueOnce(error)
      .mockResolvedValueOnce(principal);
    const store = useAdminSessionStore();
    store.configureClient(clientMock({ me }));

    await store.restore();
    expect(store.status).toBe('recovery-error');
    expect(store.accessToken).toBe('recoverable-token');
    expect(store.recoveryError).toBe(error);
    expect(window.localStorage.getItem('admin_access_token')).toBe('recoverable-token');

    await store.retryRecovery();
    expect(store.status).toBe('authenticated');
    expect(store.principal).toEqual(principal);
    expect(store.recoveryError).toBeNull();
    expect(me).toHaveBeenCalledTimes(2);
  });

  it('establishes login state and persists the issued token', async () => {
    const login = vi.fn<AdminClient['login']>().mockResolvedValue({
      accessToken: 'issued-token',
      admin: principal,
    });
    const store = useAdminSessionStore();
    store.configureClient(clientMock({ login }));

    await store.login({ username: 'operator', password: 'valid-password' });

    expect(login).toHaveBeenCalledWith({
      username: 'operator',
      password: 'valid-password',
    });
    expect(store.status).toBe('authenticated');
    expect(store.principal).toEqual(principal);
    expect(window.localStorage.getItem('admin_access_token')).toBe('issued-token');
  });

  it('clears local state even when logout fails', async () => {
    const logout = vi.fn<AdminClient['logout']>().mockRejectedValue(new Error('offline'));
    const store = useAdminSessionStore();
    store.configureClient(clientMock({ logout }));
    store.establish('active-token', principal);

    await expect(store.logout()).rejects.toThrow('offline');

    expect(store.status).toBe('guest');
    expect(store.accessToken).toBe('');
    expect(store.principal).toBeNull();
    expect(window.localStorage.getItem('admin_access_token')).toBeNull();
  });

  it('requires every permission in an action rule', () => {
    const store = useAdminSessionStore();
    store.establish('active-token', principal);

    expect(store.hasPermissions(['system.admin.read'])).toBe(true);
    expect(store.hasPermissions(['system.admin.read', 'system.admin.update'])).toBe(true);
    expect(store.hasPermissions(['system.admin.read', 'system.admin.delete'])).toBe(false);
  });
});
