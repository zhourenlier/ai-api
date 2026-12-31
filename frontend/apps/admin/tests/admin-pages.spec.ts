import { flushPromises, shallowMount } from '@vue/test-utils';
import { createPinia, setActivePinia, type Pinia } from 'pinia';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import {
  ApiError,
  type Admin,
  type AdminClient,
  type AdminGroup,
  type Principal,
} from '../packages/api-client/src';
import { ADMIN_API_KEY } from '../src/app/services';
import { useAdminSessionStore } from '../src/modules/auth/session';
import AdminsPage from '../src/modules/system/AdminsPage.vue';
import GroupsPage from '../src/modules/system/GroupsPage.vue';

const rootAdmin: Admin = {
  id: 1,
  username: 'root',
  displayName: 'Root',
  status: 1,
  isRoot: true,
  groupIds: [1],
  groups: [{ id: 1, name: 'root', isRoot: true }],
  createdAt: '2026-08-24T00:00:00Z',
};

const rootGroup: AdminGroup = {
  id: 1,
  name: 'root',
  description: 'Protected root group',
  isRoot: true,
  permissionCodes: ['system.admin.read'],
  adminCount: 1,
  createdAt: '2026-08-24T00:00:00Z',
};

function apiMock(overrides: Partial<AdminClient> = {}): AdminClient {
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
    listOperationLogs: vi.fn(),
    getOperationLog: vi.fn(),
    listLoginLogs: vi.fn(),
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
    listPointsPlans: vi.fn().mockResolvedValue({ items: [], total: 0, page: 1, pageSize: 20 }),
    getPointsPlan: vi.fn(),
    createPointsPlan: vi.fn(),
    updatePointsPlan: vi.fn(),
    deletePointsPlan: vi.fn(),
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
    getProductSmsSetting: vi.fn().mockResolvedValue({
      product: {
        signName: '',
        scenes: { login: { templateId: '', signName: '' }, bind: { templateId: '', signName: '' } },
      },
      global: {
        provider: 'log',
        signName: '',
        scenes: { login: { templateId: '', signName: '' }, bind: { templateId: '', signName: '' } },
      },
      effective: {
        login: { signName: '', templateId: '' },
        bind: { signName: '', templateId: '' },
      },
    }),
    updateProductSmsSetting: vi.fn(),
    getPlatformDashboard: vi.fn(),
    getProductDashboard: vi.fn(),
    ...overrides,
  };
}

function principal(permissions: string[]): Principal {
  return {
    id: 8,
    username: 'operator',
    displayName: 'Operator',
    permissions,
  };
}

function setup(permissions: string[]) {
  const pinia = createPinia();
  setActivePinia(pinia);
  const session = useAdminSessionStore();
  session.establish('token', principal(permissions));
  return pinia;
}

function mountPage(
  component: typeof AdminsPage | typeof GroupsPage,
  pinia: Pinia,
  api: AdminClient,
) {
  return shallowMount(component, {
    global: {
      plugins: [pinia],
      provide: { [ADMIN_API_KEY as symbol]: api },
      stubs: {
        ElAlert: true,
        ElButton: true,
        ElCard: true,
        ElCheckbox: true,
        ElCheckboxGroup: true,
        ElDialog: true,
        ElEmpty: true,
        ElForm: true,
        ElFormItem: true,
        ElInput: true,
        ElOption: true,
        ElPagination: true,
        ElPopconfirm: true,
        ElSelect: true,
        ElSkeleton: true,
        ElTable: true,
        ElTableColumn: true,
        ElTag: true,
        ElTooltip: true,
      },
    },
  });
}

beforeEach(() => {
  window.localStorage?.clear();
});

describe('Admin management page states and permissions', () => {
  it('loads the admin list without requesting the group catalog when auxiliary permission is absent', async () => {
    const pinia = setup(['system.admin.read']);
    const api = apiMock();

    const wrapper = mountPage(AdminsPage, pinia, api);
    await flushPromises();

    expect(api.listAdmins).toHaveBeenCalledOnce();
    expect(api.listAdminGroups).not.toHaveBeenCalled();
    expect((wrapper.vm as unknown as { loading: boolean }).loading).toBe(false);
  });

  it('keeps a list failure as a retryable page error', async () => {
    const error = new ApiError({
      message: 'list unavailable',
      httpStatus: 503,
      code: 'UNAVAILABLE',
      requestId: 'failed-list',
    });
    const pinia = setup(['system.admin.read']);
    const api = apiMock({
      listAdmins: vi.fn<AdminClient['listAdmins']>().mockRejectedValue(error),
    });

    const wrapper = mountPage(AdminsPage, pinia, api);
    await flushPromises();
    const page = wrapper.vm as unknown as { error: unknown; loading: boolean };

    expect(page.loading).toBe(false);
    expect(page.error).toBe(error);
  });

  it('blocks every dangerous root admin operation before calling the API', async () => {
    const pinia = setup([
      'system.admin.read',
      'system.admin.create',
      'system.admin.update',
      'system.admin.delete',
      'system.admin-group.read',
    ]);
    const api = apiMock();
    const wrapper = mountPage(AdminsPage, pinia, api);
    await flushPromises();
    const page = wrapper.vm as unknown as {
      dialogVisible: boolean;
      openEditDialog(admin: Admin): void;
      remove(admin: Admin): Promise<void>;
      resetPassword(admin: Admin): Promise<void>;
    };

    page.openEditDialog(rootAdmin);
    await page.remove(rootAdmin);
    await page.resetPassword(rootAdmin);

    expect(page.dialogVisible).toBe(false);
    expect(api.updateAdmin).not.toHaveBeenCalled();
    expect(api.deleteAdmin).not.toHaveBeenCalled();
    expect(api.resetAdminPassword).not.toHaveBeenCalled();
  });

  it('does not request permissions or open the group editor without auxiliary permission', async () => {
    const pinia = setup(['system.admin-group.read']);
    const api = apiMock();
    const wrapper = mountPage(GroupsPage, pinia, api);
    await flushPromises();
    const page = wrapper.vm as unknown as {
      dialogVisible: boolean;
      openDialog(group?: AdminGroup): Promise<void>;
    };

    await page.openDialog();

    expect(page.dialogVisible).toBe(false);
    expect(api.listAdminGroups).toHaveBeenCalledOnce();
    expect(api.listPermissions).not.toHaveBeenCalled();
  });

  it('blocks root group edit and delete even with every action permission', async () => {
    const pinia = setup([
      'system.admin-group.read',
      'system.admin-group.update',
      'system.admin-group.delete',
      'system.permission.read',
    ]);
    const api = apiMock();
    const wrapper = mountPage(GroupsPage, pinia, api);
    await flushPromises();
    const page = wrapper.vm as unknown as {
      dialogVisible: boolean;
      openDialog(group?: AdminGroup): Promise<void>;
      remove(group: AdminGroup): Promise<void>;
    };

    await page.openDialog(rootGroup);
    await page.remove(rootGroup);

    expect(page.dialogVisible).toBe(false);
    expect(api.updateAdminGroup).not.toHaveBeenCalled();
    expect(api.deleteAdminGroup).not.toHaveBeenCalled();
    expect(api.listPermissions).not.toHaveBeenCalled();
  });
});
