/**
 * 模块说明：管理后台积分操作单（user_point_ops）筛选、分页查询与滞留单手工重推组合式逻辑。
 */
import { ElMessage } from 'element-plus';
import { reactive, ref } from 'vue';
import type { AdminPointOpItem } from '@project/api-client';
import { useAdminApi } from '../../app/services';
import { useAdminProductStore } from '../product/product-store';

/** 组装积分操作单监控 Tab 的筛选状态、分页拉取与滞留单重推逻辑。 */
export function usePointOpsTab(onError: (err: unknown) => void) {
  const adminApi = useAdminApi();
  const productStore = useAdminProductStore();

  const opsLoading = ref(false);
  const ops = ref<AdminPointOpItem[]>([]);
  const opsTotal = ref(0);
  const opsPage = ref(1);
  const opsPageSize = ref(20);

  const opsFilter = reactive({
    userId: '',
    opType: undefined as number | undefined,
    status: undefined as number | undefined,
    idempotencyKey: '',
  });

  /** 按筛选条件分页加载产品子库 user_point_ops 操作凭证列表。 */
  async function loadOps() {
    if (!productStore.currentProductKey) {
      ops.value = [];
      opsTotal.value = 0;
      return;
    }
    opsLoading.value = true;
    onError(null);
    try {
      const uid = Number(opsFilter.userId);
      const res = await adminApi.listPointOps({
        userId: Number.isInteger(uid) && uid > 0 ? uid : undefined,
        opType: opsFilter.opType,
        status: opsFilter.status,
        idempotencyKey: opsFilter.idempotencyKey.trim() || undefined,
        page: opsPage.value,
        pageSize: opsPageSize.value,
      });
      ops.value = res.items;
      opsTotal.value = res.total;
    } catch (err) {
      onError(err);
    } finally {
      opsLoading.value = false;
    }
  }

  /** 执行操作单检索并重置到第 1 页。 */
  function handleOpsSearch() {
    opsPage.value = 1;
    void loadOps();
  }

  /** 切换操作单分页页码并刷新列表。 */
  function handleOpsPageChange(nextPage: number) {
    opsPage.value = nextPage;
    void loadOps();
  }

  /** 手动重推滞留处理中的异步积分队列单。 */
  async function handleRequeueOp(row: AdminPointOpItem) {
    onError(null);
    try {
      await adminApi.requeuePointOp(row.id);
      ElMessage.success(`操作单 ${row.opNo} 已重新推入队列`);
      await loadOps();
    } catch (err) {
      onError(err);
    }
  }

  return {
    opsLoading,
    ops,
    opsTotal,
    opsPage,
    opsPageSize,
    opsFilter,
    loadOps,
    handleOpsSearch,
    handleOpsPageChange,
    handleRequeueOp,
  };
}
