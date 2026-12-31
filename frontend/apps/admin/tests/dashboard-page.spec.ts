import { nextTick } from 'vue';
import { createPinia, setActivePinia } from 'pinia';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type {
  AdminClient,
  AdminPlatformDashboard,
  AdminProductDashboard,
} from '@project/api-client';
import { useAdminSessionStore } from '../src/modules/auth/session';
import { useAdminProductStore } from '../src/modules/product/product-store';
import {
  buildRecentDateRange,
  formatYuan,
  useDashboardPage,
} from '../src/modules/dashboard/useDashboardPage';

const samplePlatform: AdminPlatformDashboard = {
  startDate: '2026-12-02',
  endDate: '2026-12-31',
  summary: {
    newUsers: 120,
    totalDau: 500,
    paidOrders: 30,
    paidUsers: 25,
    paidAmountCents: 19900,
    refundOrders: 1,
    refundAmountCents: 900,
    netAmountCents: 19000,
    payConversionRate: 5,
  },
  trends: [],
  products: [],
};

const sampleProduct: AdminProductDashboard = {
  startDate: '2026-12-02',
  endDate: '2026-12-31',
  summary: samplePlatform.summary,
  trends: [],
  funnel: { newUsers: 120, totalDau: 500, paidUsers: 25 },
  topPlans: [],
  topSources: [],
};

describe('Dashboard composable', () => {
  beforeEach(() => {
    setActivePinia(createPinia());
  });

  it('formats cents to yuan and builds date range', () => {
    expect(formatYuan(19900)).toBe('¥199.00');
    expect(formatYuan(0)).toBe('¥0.00');
    const [start, end] = buildRecentDateRange(7);
    expect(start).toMatch(/^\d{4}-\d{2}-\d{2}$/);
    expect(end).toMatch(/^\d{4}-\d{2}-\d{2}$/);
  });

  it('loads platform dashboard by default and reloads product dashboard when product changes', async () => {
    const api = {
      getPlatformDashboard: vi.fn().mockResolvedValue(samplePlatform),
      getProductDashboard: vi.fn().mockResolvedValue(sampleProduct),
    } as unknown as AdminClient;
    const session = useAdminSessionStore();
    session.establish('token', {
      id: 1,
      username: 'root',
      displayName: 'Root',
      permissions: ['system.dashboard.read', 'product.dashboard.read'],
    });
    const productStore = useAdminProductStore();
    productStore.selectProduct('test');

    const page = useDashboardPage(api, session);
    expect(page.mode.value).toBe('platform');
    await page.load();
    expect(api.getPlatformDashboard).toHaveBeenCalledOnce();
    expect(page.activeSummary.value?.netAmountCents).toBe(19000);

    page.mode.value = 'product';
    await page.load();
    expect(api.getProductDashboard).toHaveBeenCalledTimes(1);

    productStore.selectProduct('app_b');
    await nextTick();
    expect(api.getProductDashboard).toHaveBeenCalledTimes(2);
  });
});
