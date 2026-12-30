/**
 * 模块说明：管理后台多类型套餐页面通用 CRUD Composable，收口分页查询、二级索引筛选、启停与软删除公共逻辑。
 */
import { onMounted, ref, watch, type Ref } from 'vue';
import { ElMessage, ElMessageBox } from 'element-plus';
import type { AdminPlanPaymentConfig, PlanStatus } from '@project/api-client';
import { PLAN_STATUS } from '../../shared/status';
import { useAdminSessionStore } from '../auth/session';
import { useAdminProductStore } from '../product/product-store';
import {
  buildPaymentConfigPayload,
  centsToYuan,
  createDefaultPlanBaseForm,
  parseParamsJson,
  stringifyParamsJson,
  yuanToCents,
  type PlanBaseFormState,
} from './plan-form';

/** 套餐行记录公共字段约束。 */
export interface PlanRowBase {
  id: number;
  code: string;
  name: string;
  subtitle: string;
  badge: string;
  currency: string;
  priceCents: number;
  originalPriceCents: number;
  allowCustomPrice?: boolean;
  status: PlanStatus;
  sortOrder: number;
  paymentConfig: AdminPlanPaymentConfig;
  params?: Record<string, unknown>;
  remark: string;
}

/** 套餐列表查询通用参数。 */
export interface PlanCrudListQuery {
  page?: number;
  pageSize?: number;
  keyword?: string;
  status?: PlanStatus;
  iosProductId?: string;
  wechatMchId?: string;
  alipayMchId?: string;
}

/** 套餐公共写入载荷结构。 */
export interface PlanCrudBasePayload {
  code: string;
  name: string;
  subtitle: string;
  badge: string;
  currency: string;
  priceCents: number;
  originalPriceCents: number;
  allowCustomPrice?: boolean;
  status: PlanStatus;
  sortOrder: number;
  paymentConfig: AdminPlanPaymentConfig;
  params: Record<string, unknown>;
  remark: string;
}

/** 泛型套餐管理页初始化配置项。 */
export interface PlanCrudPageOptions<TRow extends PlanRowBase, TInfoForm, TCreateInput> {
  label: string;
  createDefaultInfo: () => TInfoForm;
  extractInfo: (row: TRow) => TInfoForm;
  buildPayload: (base: PlanCrudBasePayload, info: TInfoForm) => TCreateInput;
  list: (query: PlanCrudListQuery) => Promise<{ items: TRow[]; total: number }>;
  create: (payload: TCreateInput) => Promise<unknown>;
  update: (id: number, payload: TCreateInput) => Promise<unknown>;
  updateStatus: (id: number, status: PlanStatus) => Promise<unknown>;
  remove: (id: number) => Promise<unknown>;
}

/** 组装按类型隔离的套餐分页列表、筛选、弹窗编辑、启停切换与软删除状态管理。 */
export function usePlanCrudPage<TRow extends PlanRowBase, TInfoForm, TCreateInput>(
  options: PlanCrudPageOptions<TRow, TInfoForm, TCreateInput>,
) {
  const session = useAdminSessionStore();
  const productStore = useAdminProductStore();

  const items = ref<TRow[]>([]) as Ref<TRow[]>;
  const total = ref(0);
  const page = ref(1);
  const pageSize = ref(20);
  const loading = ref(false);
  const error = ref<unknown>(null);

  const keyword = ref('');
  const statusFilter = ref<PlanStatus | ''>('');
  const iosProductIdFilter = ref('');
  const wechatMchIdFilter = ref('');
  const alipayMchIdFilter = ref('');

  const dialogVisible = ref(false);
  const editingId = ref<number | null>(null);
  const submitting = ref(false);
  const baseForm = ref<PlanBaseFormState>(createDefaultPlanBaseForm());
  const infoForm = ref<TInfoForm>(options.createDefaultInfo()) as Ref<TInfoForm>;

  /** 加载当前所选子产品下的未软删除套餐分页列表。 */
  async function loadPlans() {
    if (!productStore.currentProductKey) {
      items.value = [];
      total.value = 0;
      return;
    }
    loading.value = true;
    error.value = null;
    try {
      const result = await options.list({
        page: page.value,
        pageSize: pageSize.value,
        keyword: keyword.value.trim() || undefined,
        status: statusFilter.value === '' ? undefined : statusFilter.value,
        iosProductId: iosProductIdFilter.value.trim() || undefined,
        wechatMchId: wechatMchIdFilter.value.trim() || undefined,
        alipayMchId: alipayMchIdFilter.value.trim() || undefined,
      });
      items.value = result.items;
      total.value = result.total;
    } catch (err) {
      error.value = err;
    } finally {
      loading.value = false;
    }
  }

  /** 执行筛选查询并回到第一页。 */
  function handleSearch() {
    page.value = 1;
    void loadPlans();
  }

  /** 重置全部筛选条件并重新加载列表。 */
  function handleReset() {
    keyword.value = '';
    statusFilter.value = '';
    iosProductIdFilter.value = '';
    wechatMchIdFilter.value = '';
    alipayMchIdFilter.value = '';
    page.value = 1;
    void loadPlans();
  }

  /** 打开新建弹窗并重置为默认值。 */
  function openCreateDialog() {
    editingId.value = null;
    baseForm.value = createDefaultPlanBaseForm();
    infoForm.value = options.createDefaultInfo();
    dialogVisible.value = true;
  }

  /** 打开编辑弹窗并回填选中行公共字段与类型专属权益。 */
  function openEditDialog(row: TRow) {
    editingId.value = row.id;
    baseForm.value = {
      code: row.code,
      name: row.name,
      subtitle: row.subtitle,
      badge: row.badge,
      currency: row.currency,
      priceYuan: centsToYuan(row.priceCents),
      originalPriceYuan: centsToYuan(row.originalPriceCents),
      allowCustomPrice: Boolean(row.allowCustomPrice),
      status: row.status,
      sortOrder: row.sortOrder,
      remark: row.remark,
      wechatMchId: row.paymentConfig.wechatMchId ?? '',
      alipayMchId: row.paymentConfig.alipayMchId ?? '',
      iosProductId: row.paymentConfig.iosProductId ?? '',
      androidProductId: row.paymentConfig.androidProductId ?? '',
      autoRenew: Boolean(row.paymentConfig.autoRenew),
      paramsJson: stringifyParamsJson(row.params),
    };
    infoForm.value = options.extractInfo(row);
    dialogVisible.value = true;
  }

  /** 校验公共与专属字段后提交新增或更新请求。 */
  async function submitForm() {
    const code = baseForm.value.code.trim();
    const name = baseForm.value.name.trim();
    if (!code || !name) {
      ElMessage.warning('请填写套餐编码与套餐名称');
      return;
    }
    const parsedParams = parseParamsJson(baseForm.value.paramsJson);
    if (!parsedParams.ok) {
      ElMessage.warning(parsedParams.message ?? '扩展参数格式有误');
      return;
    }
    const basePayload: PlanCrudBasePayload = {
      code,
      name,
      subtitle: baseForm.value.subtitle.trim(),
      badge: baseForm.value.badge.trim(),
      currency: baseForm.value.currency.trim().toUpperCase() || 'CNY',
      priceCents: yuanToCents(baseForm.value.priceYuan),
      originalPriceCents: yuanToCents(baseForm.value.originalPriceYuan),
      allowCustomPrice: baseForm.value.allowCustomPrice,
      status: baseForm.value.status,
      sortOrder: baseForm.value.sortOrder,
      paymentConfig: buildPaymentConfigPayload(baseForm.value),
      params: parsedParams.value ?? {},
      remark: baseForm.value.remark.trim(),
    };
    const payload = options.buildPayload(basePayload, infoForm.value);
    submitting.value = true;
    error.value = null;
    try {
      if (editingId.value === null) {
        await options.create(payload);
        ElMessage.success(`${options.label}已创建`);
      } else {
        await options.update(editingId.value, payload);
        ElMessage.success(`${options.label}已更新`);
      }
      dialogVisible.value = false;
      await loadPlans();
    } catch (err) {
      error.value = err;
    } finally {
      submitting.value = false;
    }
  }

  /** 快捷切换套餐启用/禁用状态。 */
  async function toggleStatus(row: TRow) {
    const nextStatus: PlanStatus =
      row.status === PLAN_STATUS.ENABLED ? PLAN_STATUS.DISABLED : PLAN_STATUS.ENABLED;
    error.value = null;
    try {
      await options.updateStatus(row.id, nextStatus);
      ElMessage.success(nextStatus === PLAN_STATUS.ENABLED ? '套餐已启用' : '套餐已禁用');
      await loadPlans();
    } catch (err) {
      error.value = err;
    }
  }

  /** 二次确认后软删除指定套餐。 */
  async function handleSoftDelete(row: TRow) {
    try {
      await ElMessageBox.confirm(
        `确认删除${options.label}「${row.name}」（编码：${row.code}）吗？删除后将不再对客户端展示。`,
        '软删除确认',
        { type: 'warning' },
      );
      await options.remove(row.id);
      ElMessage.success(`${options.label}已删除`);
      await loadPlans();
    } catch (err) {
      if (err !== 'cancel' && err !== 'close') {
        error.value = err;
      }
    }
  }

  watch(
    () => productStore.currentProductKey,
    () => {
      page.value = 1;
      void loadPlans();
    },
  );

  onMounted(() => {
    void loadPlans();
  });

  return {
    session,
    productStore,
    items,
    total,
    page,
    pageSize,
    loading,
    error,
    keyword,
    statusFilter,
    iosProductIdFilter,
    wechatMchIdFilter,
    alipayMchIdFilter,
    dialogVisible,
    editingId,
    submitting,
    baseForm,
    infoForm,
    loadPlans,
    handleSearch,
    handleReset,
    openCreateDialog,
    openEditDialog,
    submitForm,
    toggleStatus,
    handleSoftDelete,
  };
}
