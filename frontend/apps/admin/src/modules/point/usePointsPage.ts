/**
 * 模块说明：管理后台会员积分管理页面组合式逻辑（用户分页批次查看、按年流水与操作单监控及路由联动）。
 */
import { ElMessage } from 'element-plus';
import { onMounted, reactive, ref, watch } from 'vue';
import { useRoute } from 'vue-router';
import type {
  AdminPointLogItem,
  AdminUserPointBucket,
  AdminUserPointsDetail,
} from '@project/api-client';
import { useAdminApi } from '../../app/services';
import { useAdminProductStore } from '../product/product-store';
import { useAdminSessionStore } from '../auth/session';
import { usePointAdjustDialogs } from './usePointAdjustDialogs';
import { usePointOpsTab } from './usePointOpsTab';

/** 计算单个积分批次的展示状态标签（含尚未跑定时清理的自然到期临时批次提示）。 */
export function resolveBucketStatusView(bucket: AdminUserPointBucket): {
  label: string;
  type: 'success' | 'warning' | 'info' | 'danger';
} {
  if (bucket.status === 2) return { label: '已过期', type: 'info' };
  if (bucket.status === 3) return { label: '已耗尽', type: 'info' };
  if (bucket.pointType === 2 && bucket.expireAt && Date.parse(bucket.expireAt) <= Date.now()) {
    return { label: '已到期', type: 'warning' };
  }
  return { label: '有效', type: 'success' };
}

/** 组装会员积分页面的响应式状态、分页流水、操作单监控与用户批次查询交互。 */
export function usePointsPage() {
  const route = useRoute();
  const adminApi = useAdminApi();
  const session = useAdminSessionStore();
  const productStore = useAdminProductStore();

  const activeTab = ref<'logs' | 'ops'>('logs');
  const loading = ref(false);
  const error = ref<unknown>(null);
  const logs = ref<AdminPointLogItem[]>([]);
  const total = ref(0);
  const page = ref(1);
  const pageSize = ref(20);

  const filter = reactive({
    userId: '',
    year: new Date().getFullYear(),
    bizType: undefined as number | undefined,
    direction: undefined as number | undefined,
    idempotencyKey: '',
  });

  const inspectUserId = ref('');
  const inspectLoading = ref(false);
  const bucketIncludeInactive = ref(false);
  const bucketPage = ref(1);
  const bucketPageSize = 20;
  const userDetail = ref<AdminUserPointsDetail | null>(null);

  const opsTab = usePointOpsTab((err) => {
    error.value = err;
  });

  const dialogs = usePointAdjustDialogs({
    getInspectUserId: () => inspectUserId.value,
    onError: (err) => {
      error.value = err;
    },
    onMutated: async (uid, detail) => {
      inspectUserId.value = String(uid);
      userDetail.value = detail;
      await Promise.all([loadLogs(), opsTab.loadOps()]);
    },
  });

  /** 按当前年份与筛选条件加载产品子库积分变动流水。 */
  async function loadLogs() {
    if (!productStore.currentProductKey) {
      logs.value = [];
      total.value = 0;
      return;
    }
    loading.value = true;
    error.value = null;
    try {
      const uid = Number(filter.userId);
      const res = await adminApi.listPointLogs({
        userId: Number.isInteger(uid) && uid > 0 ? uid : undefined,
        year: filter.year || undefined,
        bizType: filter.bizType,
        direction: filter.direction,
        idempotencyKey: filter.idempotencyKey.trim() || undefined,
        page: page.value,
        pageSize: pageSize.value,
      });
      logs.value = res.items;
      total.value = res.total;
    } catch (err) {
      error.value = err;
    } finally {
      loading.value = false;
    }
  }

  /** 查询指定用户的实时积分汇总与分页永久/活动/临时批次明细。 */
  async function loadUserPoints(resetPage = true) {
    const uid = Number(inspectUserId.value);
    if (!Number.isInteger(uid) || uid <= 0) {
      ElMessage.warning('请输入有效的正整数用户 ID');
      return;
    }
    if (resetPage) bucketPage.value = 1;
    inspectLoading.value = true;
    error.value = null;
    try {
      userDetail.value = await adminApi.getUserPoints(uid, {
        includeInactive: bucketIncludeInactive.value,
        page: bucketPage.value,
        pageSize: bucketPageSize,
      });
    } catch (err) {
      error.value = err;
    } finally {
      inspectLoading.value = false;
    }
  }

  /** 切换是否展示已过期/已耗尽历史批次并重新加载第 1 页。 */
  function handleBucketInactiveToggle(next: boolean) {
    bucketIncludeInactive.value = next;
    void loadUserPoints(true);
  }

  /** 翻页查看目标用户的积分批次明细。 */
  function handleBucketPageChange(nextPage: number) {
    bucketPage.value = nextPage;
    void loadUserPoints(false);
  }

  /** 执行年度流水筛选查询并重置到第 1 页。 */
  function handleSearch() {
    page.value = 1;
    void loadLogs();
  }

  /** 响应顶部路由查询参数 ?userId= 自动加载对应用户的批次、流水与操作单。 */
  function applyRouteUserFilter() {
    const raw = typeof route.query.userId === 'string' ? route.query.userId.trim() : '';
    const uid = Number(raw);
    if (Number.isInteger(uid) && uid > 0) {
      inspectUserId.value = String(uid);
      filter.userId = String(uid);
      opsTab.opsFilter.userId = String(uid);
      void loadUserPoints(true);
    }
  }

  watch(
    () => productStore.currentProductKey,
    () => {
      userDetail.value = null;
      page.value = 1;
      opsTab.opsPage.value = 1;
      void loadLogs();
      if (activeTab.value === 'ops') void opsTab.loadOps();
    },
  );

  watch(activeTab, (next) => {
    if (next === 'ops') void opsTab.loadOps();
  });

  onMounted(() => {
    applyRouteUserFilter();
    void loadLogs();
  });

  return {
    session,
    productStore,
    activeTab,
    loading,
    error,
    logs,
    total,
    page,
    pageSize,
    filter,
    inspectUserId,
    inspectLoading,
    bucketIncludeInactive,
    userDetail,
    ...dialogs,
    ...opsTab,
    loadLogs,
    loadUserPoints,
    handleBucketInactiveToggle,
    handleBucketPageChange,
    handleSearch,
    bucketStatusView: resolveBucketStatusView,
  };
}
