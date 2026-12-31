import { createPinia, setActivePinia } from 'pinia';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ApiError, type Admin, type AdminClient, type AdminGroup } from '@project/api-client';
import { useAdminsPage } from '../src/modules/system/useAdminsPage';
import { useGroupsPage } from '../src/modules/system/useGroupsPage';
import { useAuditLogList } from '../src/modules/audit/useAuditLogList';
import { useAdminSessionStore } from '../src/modules/auth/session';

function client(overrides: Partial<AdminClient> = {}): AdminClient {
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
    listPermissions: vi.fn().mockResolvedValue([]),
    listAdmins: vi.fn().mockResolvedValue({ items: [], total: 0, page: 1, pageSize: 20 }),
    createAdmin: vi.fn(),
    updateAdmin: vi.fn(),
    deleteAdmin: vi.fn(),
    resetAdminPassword: vi.fn(),
    resetAdminTotp: vi.fn(),
    unlockAdmin: vi.fn(),
    listAdminGroups: vi.fn().mockResolvedValue([]),
    createAdminGroup: vi.fn(),
    updateAdminGroup: vi.fn(),
    deleteAdminGroup: vi.fn(),
    listOperationLogs: vi.fn().mockResolvedValue({ items: [], total: 0, page: 1, pageSize: 20 }),
    listLoginLogs: vi.fn().mockResolvedValue({ items: [], total: 0, page: 1, pageSize: 20 }),
    getOperationLog: vi.fn(),
    listProducts: vi.fn().mockResolvedValue({ items: [], total: 0, page: 1, pageSize: 20 }),
    listProductOptions: vi.fn().mockResolvedValue([]),
    getProduct: vi.fn(),
    createProduct: vi.fn(),
    updateProduct: vi.fn(),
    provisionProduct: vi.fn(),
    listMaintenanceNotices: vi
      .fn()
      .mockResolvedValue({ items: [], total: 0, page: 1, pageSize: 20 }),
    createMaintenanceNotice: vi.fn(),
    updateMaintenanceNotice: vi.fn(),
    deleteMaintenanceNotice: vi.fn(),
    listProductUsers: vi.fn().mockResolvedValue({ items: [], total: 0, page: 1, pageSize: 20 }),
    createProductUser: vi.fn(),
    getProductUser: vi.fn(),
    updateProductUser: vi.fn(),
    resetProductUserPassword: vi.fn(),
    cancelProductUser: vi.fn(),
    listProductUserOperationLogs: vi
      .fn()
      .mockResolvedValue({ items: [], nextCursor: 0, hasMore: false }),
    listProductUserSessions: vi
      .fn()
      .mockResolvedValue({ items: [], total: 0, page: 1, pageSize: 20 }),
    revokeProductUserSessions: vi.fn(),
    getProductAuthSetting: vi.fn().mockResolvedValue({
      passwordRegisterEnabled: true,
      passwordLoginEnabled: true,
      maxDevices: 3,
    }),
    updateProductAuthSetting: vi.fn(),
    listSources: vi.fn().mockResolvedValue({ items: [], total: 0, page: 1, pageSize: 20 }),
    createSource: vi.fn(),
    deleteSource: vi.fn(),
    listSourceDailyStats: vi.fn().mockResolvedValue([]),
    listSourceEventLogs: vi.fn().mockResolvedValue({ items: [], total: 0, page: 1, pageSize: 20 }),
    batchQuery: vi.fn().mockResolvedValue({ results: {} }),
    encryptCryptoPayload: vi.fn(),
    decryptCryptoPayload: vi.fn(),
    listOAuthSubjects: vi.fn().mockResolvedValue([]),
    createOAuthSubject: vi.fn(),
    updateOAuthSubject: vi.fn(),
    deleteOAuthSubject: vi.fn(),
    listOAuthApps: vi.fn().mockResolvedValue([]),
    listOAuthAppOptions: vi.fn().mockResolvedValue({ subjects: [], apps: [] }),
    createOAuthApp: vi.fn(),
    updateOAuthApp: vi.fn(),
    deleteOAuthApp: vi.fn(),
    getProductOAuthSetting: vi.fn().mockResolvedValue({ productId: 1, items: [] }),
    updateProductOAuthSetting: vi.fn(),
    listMembershipPlans: vi.fn().mockResolvedValue({ items: [], total: 0, page: 1, pageSize: 20 }),
    getMembershipPlan: vi.fn(),
    createMembershipPlan: vi.fn(),
    updateMembershipPlan: vi.fn(),
    deleteMembershipPlan: vi.fn(),
    listPointsPlans: vi.fn().mockResolvedValue({ items: [], total: 0, page: 1, pageSize: 20 }),
    getPointsPlan: vi.fn(),
    createPointsPlan: vi.fn(),
    updatePointsPlan: vi.fn(),
    deletePointsPlan: vi.fn(),
    listCoupons: vi.fn().mockResolvedValue({ items: [], total: 0, page: 1, pageSize: 20 }),
    getCoupon: vi.fn(),
    createCoupon: vi.fn(),
    updateCoupon: vi.fn(),
    deleteCoupon: vi.fn(),
    grantCoupon: vi.fn(),
    listUserCoupons: vi.fn().mockResolvedValue({ items: [], total: 0, page: 1, pageSize: 20 }),
    revokeUserCoupon: vi.fn(),
    listCouponUsages: vi.fn().mockResolvedValue({ items: [], total: 0, page: 1, pageSize: 20 }),
    getUserMembership: vi.fn(),
    listMembershipGrants: vi.fn().mockResolvedValue({ items: [], total: 0, page: 1, pageSize: 20 }),
    grantMembership: vi.fn(),
    revokeMembershipGrant: vi.fn(),
    listOrders: vi.fn().mockResolvedValue({ items: [], total: 0, page: 1, pageSize: 20 }),
    getOrder: vi.fn(),
    listTempOrders: vi.fn().mockResolvedValue({ items: [], total: 0, page: 1, pageSize: 20 }),
    refundOrder: vi.fn(),
    retryOrderFulfill: vi.fn(),
    syncTempOrderPay: vi.fn(),
    listOrderRefunds: vi.fn().mockResolvedValue({ items: [], total: 0, page: 1, pageSize: 20 }),
    getPaymentCallbackSetting: vi.fn(),
    updatePaymentCallbackSetting: vi.fn(),
    listOrderCallbacks: vi.fn().mockResolvedValue({ items: [], total: 0, page: 1, pageSize: 20 }),
    retryOrderCallback: vi.fn(),
    listPaymentAccounts: vi.fn(),
    listPaymentAccountOptions: vi.fn(),
    createPaymentAccount: vi.fn(),
    updatePaymentAccount: vi.fn(),
    deletePaymentAccount: vi.fn(),
    getProductPaymentChannels: vi.fn(),
    updateProductPaymentChannels: vi.fn(),
    getPointsSetting: vi
      .fn()
      .mockResolvedValue({ activityMaxPoints: 1000, activityExpireDays: 30 }),
    updatePointsSetting: vi.fn(),
    getUserPoints: vi.fn(),
    grantUserPoints: vi.fn(),
    deductUserPoints: vi.fn(),
    listPointOps: vi.fn().mockResolvedValue({ items: [], total: 0, page: 1, pageSize: 20 }),
    requeuePointOp: vi.fn(),
    listPointLogs: vi.fn().mockResolvedValue({ items: [], total: 0, page: 1, pageSize: 20 }),
    listSmsLogs: vi.fn().mockResolvedValue({ items: [], total: 0, page: 1, pageSize: 20 }),
    getProductSmsSetting: vi.fn(),
    updateProductSmsSetting: vi.fn(),
    getPlatformDashboard: vi.fn(),
    getProductDashboard: vi.fn(),
    ...overrides,
  };
}

function session(permissions: string[]) {
  const store = useAdminSessionStore();
  store.establish('token', { id: 7, username: 'operator', displayName: 'Operator', permissions });
  return store;
}

beforeEach(() => {
  window.localStorage?.clear();
  setActivePinia(createPinia());
});

describe('Admin page state', () => {
  it('validates a form before issuing requests and reloads after successful creation', async () => {
    const api = client();
    const state = useAdminsPage(api, session(['system.admin.create', 'system.admin-group.read']));
    state.openCreateDialog();
    await state.save();
    expect(state.formError.value).not.toBe('');
    expect(api.createAdmin).not.toHaveBeenCalled();
    state.form.value = {
      username: ' new-user ',
      displayName: ' Operator ',
      password: 'long-password-123',
      status: 1,
      groupIds: [2],
    };
    await state.save();
    expect(api.createAdmin).toHaveBeenCalledWith({
      username: 'new-user',
      displayName: 'Operator',
      password: 'long-password-123',
      status: 1,
      groupIds: [2],
    });
    expect(api.listAdmins).toHaveBeenCalledOnce();
    expect(state.dialogVisible.value).toBe(false);
    expect(state.saving.value).toBe(false);
  });

  it('blocks unauthorized dialogs and protected deletion', async () => {
    const api = client();
    const state = useAdminsPage(api, session([]));
    state.openCreateDialog();
    expect(state.dialogVisible.value).toBe(false);
    await state.remove({ id: 1, isRoot: true } as Admin);
    await state.remove({ id: 2, isRoot: false } as Admin);
    expect(api.deleteAdmin).not.toHaveBeenCalled();
    await state.load();
    expect(api.listAdminGroups).not.toHaveBeenCalled();
  });

  it.each([0, 403, 500])(
    'retains request failure (%s), resets loading, and can retry',
    async (status) => {
      const failure = new ApiError({
        message: 'unavailable',
        code: 'FAILED',
        httpStatus: status,
        requestId: 'request-7',
      });
      const api = client({
        listAdmins: vi
          .fn()
          .mockRejectedValueOnce(failure)
          .mockResolvedValue({ items: [], total: 0 }),
      });
      const state = useAdminsPage(api, session([]));
      await state.load();
      expect(state.error.value).toBe(failure);
      expect(state.loading.value).toBe(false);
      await state.search();
      expect(state.error.value).toBeNull();
      expect(state.page.value).toBe(1);
    },
  );
});

describe('Group page state', () => {
  it('requires loaded permissions and a name, and reuses the loaded catalog', async () => {
    const api = client();
    const state = useGroupsPage(
      api,
      session(['system.admin-group.create', 'system.permission.read']),
    );
    await state.save();
    expect(api.createAdminGroup).not.toHaveBeenCalled();
    await state.openDialog();
    await state.save();
    expect(api.createAdminGroup).not.toHaveBeenCalled();
    state.form.value = {
      name: ' Editors ',
      description: ' Example ',
      permissionCodes: ['system.admin.read'],
      allProducts: false,
      productIds: [1, 2],
    };
    await state.save();
    expect(api.createAdminGroup).toHaveBeenCalledWith({
      name: 'Editors',
      description: 'Example',
      permissionCodes: ['system.admin.read'],
      allProducts: false,
      productIds: [1, 2],
    });
    await state.openDialog();
    expect(api.listPermissions).toHaveBeenCalledOnce();
  });

  it('blocks protected/unauthorized edits and preserves catalog failures for retry', async () => {
    const api = client({
      listPermissions: vi.fn().mockRejectedValueOnce(new Error('forbidden')).mockResolvedValue([]),
    });
    const store = session([]);
    const state = useGroupsPage(api, store);
    await state.openDialog();
    expect(state.dialogVisible.value).toBe(false);
    store.establish('token', {
      id: 7,
      username: 'operator',
      displayName: 'Operator',
      permissions: ['system.admin-group.update', 'system.permission.read'],
    });
    await state.openDialog({ isRoot: true } as AdminGroup);
    expect(state.dialogVisible.value).toBe(false);
    await state.openDialog({
      id: 4,
      isRoot: false,
      name: 'editors',
      description: '',
      permissionCodes: [],
    } as unknown as AdminGroup);
    expect(state.formError.value).toBe('forbidden');
    expect(state.loadingPermissions.value).toBe(false);
    await state.ensurePermissions();
    expect(state.permissionsLoaded.value).toBe(true);
  });
});

describe('Audit page state', () => {
  it.each(['login', 'operation'] as const)(
    'resets pagination and applies %s filters',
    async (kind) => {
      const api = client();
      const state = useAuditLogList({ kind }, api);
      state.page.value = 9;
      state.keyword.value = ' lookup ';
      state.result.value = 'failure';
      await state.search();
      expect(kind === 'login' ? api.listLoginLogs : api.listOperationLogs).toHaveBeenCalledWith({
        page: 1,
        pageSize: 20,
        result: 'failure',
        [kind === 'login' ? 'username' : 'action']: 'lookup',
      });
      expect(state.loading.value).toBe(false);
    },
  );

  it('keeps list and detail errors separate', async () => {
    const listFailure = new Error('offline');
    const detailFailure = new Error('forbidden');
    const api = client({
      listOperationLogs: vi.fn().mockRejectedValue(listFailure),
      getOperationLog: vi.fn().mockRejectedValue(detailFailure),
    });
    const state = useAuditLogList({ kind: 'operation' }, api);
    await state.load();
    await state.showDetail({
      id: 5,
      account: '',
      action: '',
      createdAt: '',
      ip: '',
      requestId: '',
      result: 'success',
    });
    expect(state.error.value).toBe(listFailure);
    expect(state.detailError.value).toBe(detailFailure);
    expect(state.detail.value).toBeNull();
  });
});
