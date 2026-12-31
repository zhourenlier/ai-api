/**
 * 模块说明：工作台经营数据大盘组合式状态，支持平台全局/单产品双视角切换、日期范围筛选与产品上下文自动刷新。
 */
import { computed, ref, watch } from 'vue';
import type {
  AdminClient,
  AdminDashboardSummary,
  AdminDashboardTrendItem,
  AdminPlatformDashboard,
  AdminProductDashboard,
} from '@project/api-client';
import { useAdminApi } from '../../app/services';
import { useAdminSessionStore, type AdminSessionStore } from '../auth/session';
import { useAdminProductStore } from '../product/product-store';

export type DashboardMode = 'platform' | 'product';

/** 将整数分格式化为带两位小数的人民币元文本。 */
export function formatYuan(cents: number): string {
  return `¥${(cents / 100).toFixed(2)}`;
}

/** 计算距今指定天数的 YYYY-MM-DD 起止日期区间。 */
export function buildRecentDateRange(days: number): [string, string] {
  const end = new Date();
  const start = new Date(end.getTime() - (days - 1) * 86400_000);
  const fmt = (d: Date) =>
    `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
  return [fmt(start), fmt(end)];
}

/** 组装工作台平台全局与单产品大盘的状态、ECharts 图表配置与刷新逻辑。 */
export function useDashboardPage(
  api: AdminClient = useAdminApi(),
  session: AdminSessionStore = useAdminSessionStore(),
) {
  const productStore = useAdminProductStore();

  const canViewPlatform = computed(() => session.hasPermissions(['system.dashboard.read']));
  const canViewProduct = computed(() => session.hasPermissions(['product.dashboard.read']));
  const hasDashboardAccess = computed(() => canViewPlatform.value || canViewProduct.value);

  const mode = ref<DashboardMode>(canViewPlatform.value ? 'platform' : 'product');
  const dateRange = ref<[string, string]>(buildRecentDateRange(30));
  const loading = ref(false);
  const error = ref<unknown>(null);
  const platformData = ref<AdminPlatformDashboard | null>(null);
  const productData = ref<AdminProductDashboard | null>(null);

  const activeSummary = computed<AdminDashboardSummary | null>(() =>
    mode.value === 'platform'
      ? (platformData.value?.summary ?? null)
      : (productData.value?.summary ?? null),
  );

  const activeTrends = computed<AdminDashboardTrendItem[]>(() =>
    mode.value === 'platform'
      ? (platformData.value?.trends ?? [])
      : (productData.value?.trends ?? []),
  );

  const revenueChartOption = computed(() => ({
    tooltip: { trigger: 'axis' },
    legend: { data: ['净营收(元)', '实付(元)', '退款(元)'] },
    grid: { left: 48, right: 20, top: 36, bottom: 28 },
    xAxis: { type: 'category', data: activeTrends.value.map((d) => d.statDate) },
    yAxis: { type: 'value' },
    series: [
      {
        name: '净营收(元)',
        type: 'line',
        smooth: true,
        data: activeTrends.value.map((d) => Number((d.netAmountCents / 100).toFixed(2))),
      },
      {
        name: '实付(元)',
        type: 'bar',
        data: activeTrends.value.map((d) => Number((d.paidAmountCents / 100).toFixed(2))),
      },
      {
        name: '退款(元)',
        type: 'line',
        data: activeTrends.value.map((d) => Number((d.refundAmountCents / 100).toFixed(2))),
      },
    ],
  }));

  const userChartOption = computed(() => ({
    tooltip: { trigger: 'axis' },
    legend: { data: ['新增用户', '日活(DAU)', '付费用户'] },
    grid: { left: 48, right: 20, top: 36, bottom: 28 },
    xAxis: { type: 'category', data: activeTrends.value.map((d) => d.statDate) },
    yAxis: { type: 'value' },
    series: [
      { name: '新增用户', type: 'bar', data: activeTrends.value.map((d) => d.newUsers) },
      { name: '日活(DAU)', type: 'line', smooth: true, data: activeTrends.value.map((d) => d.dau) },
      { name: '付费用户', type: 'line', data: activeTrends.value.map((d) => d.paidUsers) },
    ],
  }));

  const funnelChartOption = computed(() => {
    const f = productData.value?.funnel ?? { newUsers: 0, totalDau: 0, paidUsers: 0 };
    return {
      tooltip: { trigger: 'item' },
      series: [
        {
          name: '转化漏斗',
          type: 'funnel',
          left: '10%',
          width: '80%',
          data: [
            { value: f.totalDau, name: '累计日活' },
            { value: f.newUsers, name: '新增用户' },
            { value: f.paidUsers, name: '付费用户' },
          ],
        },
      ],
    };
  });

  function applyQuickDays(days: number) {
    dateRange.value = buildRecentDateRange(days);
    void load();
  }

  async function load() {
    if (!hasDashboardAccess.value) return;
    if (mode.value === 'platform' && !canViewPlatform.value) mode.value = 'product';
    if (mode.value === 'product' && !canViewProduct.value) mode.value = 'platform';
    if (mode.value === 'product' && !productStore.currentProductKey) {
      productData.value = null;
      return;
    }
    loading.value = true;
    error.value = null;
    try {
      const [startDate, endDate] = dateRange.value;
      if (mode.value === 'platform') {
        platformData.value = await api.getPlatformDashboard({ startDate, endDate });
      } else {
        productData.value = await api.getProductDashboard({ startDate, endDate });
      }
    } catch (cause) {
      error.value = cause;
    } finally {
      loading.value = false;
    }
  }

  watch(
    () => productStore.currentProductKey,
    () => {
      if (mode.value === 'product' && canViewProduct.value) {
        void load();
      }
    },
  );

  return {
    productStore,
    canViewPlatform,
    canViewProduct,
    hasDashboardAccess,
    mode,
    dateRange,
    loading,
    error,
    platformData,
    productData,
    activeSummary,
    revenueChartOption,
    userChartOption,
    funnelChartOption,
    applyQuickDays,
    load,
  };
}
