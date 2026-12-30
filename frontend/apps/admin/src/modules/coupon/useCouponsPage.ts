/**
 * 模块说明：管理后台优惠券管理页组合式逻辑（模板 CRUD、定向派发、持券明细作废与使用记录分页）。
 */
import { ElMessage } from 'element-plus';
import { onMounted, reactive, ref, watch } from 'vue';
import type {
  AdminCoupon,
  AdminCouponUpsertInput,
  AdminCouponUsage,
  AdminUserCoupon,
} from '@project/api-client';
import { useAdminApi } from '../../app/services';
import { parseOptionalPositiveInt } from '../../shared/number-input';
import { runWithConfirm } from '../../shared/useConfirmMutation';
import { useAdminSessionStore } from '../auth/session';
import { useAdminProductStore } from '../product/product-store';

export interface CouponFormState {
  code: string;
  name: string;
  isPublic: boolean;
  scopeType: number;
  discountType: number;
  discountValue: number;
  minAmountCents: number;
  expireType: number;
  expireDays: number;
  expireAt: string;
  totalCount: number;
  perUserLimit: number;
  status: number;
  remark: string;
}

/** 创建默认优惠券表单初始值。 */
function createDefaultCouponForm(): CouponFormState {
  return {
    code: '',
    name: '',
    isPublic: true,
    scopeType: 0,
    discountType: 1,
    discountValue: 1000,
    minAmountCents: 0,
    expireType: 1,
    expireDays: 7,
    expireAt: '',
    totalCount: 0,
    perUserLimit: 1,
    status: 1,
    remark: '',
  };
}

/** 格式化优惠券减免规则为可读中文文案。 */
export function formatCouponDiscount(discountType: number, discountValue: number): string {
  if (discountType === 2) {
    return `${discountValue}% 折扣（减免 ${discountValue}%）`;
  }
  return `立减 ¥${(discountValue / 100).toFixed(2)}`;
}

/** 管理端优惠券管理页面状态与交互封装。 */
export function useCouponsPage() {
  const api = useAdminApi();
  const session = useAdminSessionStore();
  const productStore = useAdminProductStore();

  const activeTab = ref<'templates' | 'userCoupons' | 'usages'>('templates');
  const loading = ref(false);
  const error = ref<unknown>(null);

  const keyword = ref('');
  const coupons = ref<AdminCoupon[]>([]);
  const couponsTotal = ref(0);
  const couponsPage = ref(1);

  const userCoupons = ref<AdminUserCoupon[]>([]);
  const userCouponsTotal = ref(0);
  const userCouponsPage = ref(1);
  const filterUserId = ref('');

  const usages = ref<AdminCouponUsage[]>([]);
  const usagesTotal = ref(0);
  const usagesPage = ref(1);
  const filterOrderNo = ref('');

  const dialogVisible = ref(false);
  const editingId = ref<number | null>(null);
  const submitting = ref(false);
  const form = reactive<CouponFormState>(createDefaultCouponForm());

  const grantDialogVisible = ref(false);
  const grantTargetCoupon = ref<AdminCoupon | null>(null);
  const grantUserId = ref<number>(1);
  const granting = ref(false);

  /** 按当前激活页签加载对应列表数据。 */
  async function loadCurrentTab() {
    if (!productStore.currentProductKey) return;
    loading.value = true;
    error.value = null;
    try {
      if (activeTab.value === 'templates') {
        const res = await api.listCoupons({
          page: couponsPage.value,
          pageSize: 20,
          keyword: keyword.value.trim() || undefined,
        });
        coupons.value = res.items;
        couponsTotal.value = res.total;
      } else if (activeTab.value === 'userCoupons') {
        const res = await api.listUserCoupons({
          page: userCouponsPage.value,
          pageSize: 20,
          userId: parseOptionalPositiveInt(filterUserId.value),
        });
        userCoupons.value = res.items;
        userCouponsTotal.value = res.total;
      } else {
        const res = await api.listCouponUsages({
          page: usagesPage.value,
          pageSize: 20,
          orderNo: filterOrderNo.value.trim() || undefined,
        });
        usages.value = res.items;
        usagesTotal.value = res.total;
      }
    } catch (err) {
      error.value = err;
    } finally {
      loading.value = false;
    }
  }

  /** 打开新建优惠券模板弹窗。 */
  function openCreateDialog() {
    editingId.value = null;
    Object.assign(form, createDefaultCouponForm());
    dialogVisible.value = true;
  }

  /** 打开编辑优惠券模板弹窗并回填字段。 */
  function openEditDialog(row: AdminCoupon) {
    editingId.value = row.id;
    Object.assign(form, {
      code: row.code,
      name: row.name,
      isPublic: row.isPublic,
      scopeType: row.scopeType,
      discountType: row.discountType,
      discountValue: row.discountValue,
      minAmountCents: row.minAmountCents,
      expireType: row.expireType,
      expireDays: row.expireDays,
      expireAt: row.expireAt ?? '',
      totalCount: row.totalCount,
      perUserLimit: row.perUserLimit,
      status: row.status,
      remark: row.remark,
    });
    dialogVisible.value = true;
  }

  /** 提交新增或编辑优惠券模板表单。 */
  async function submitForm() {
    submitting.value = true;
    error.value = null;
    try {
      const payload: AdminCouponUpsertInput = {
        code: form.code.trim(),
        name: form.name.trim(),
        isPublic: form.isPublic,
        scopeType: form.scopeType as 0 | 1 | 2,
        planTypes: [],
        planIds: [],
        discountType: form.discountType as 1 | 2,
        discountValue: form.discountValue,
        minAmountCents: form.minAmountCents,
        expireType: form.expireType as 1 | 2,
        expireDays: form.expireDays,
        expireAt: form.expireType === 2 && form.expireAt ? form.expireAt : undefined,
        totalCount: form.totalCount,
        perUserLimit: form.perUserLimit,
        status: form.status as 0 | 1,
        remark: form.remark.trim(),
      };
      if (editingId.value === null) {
        await api.createCoupon(payload);
        ElMessage.success('优惠券已创建');
      } else {
        await api.updateCoupon(editingId.value, payload);
        ElMessage.success('优惠券已更新');
      }
      dialogVisible.value = false;
      await loadCurrentTab();
    } catch (err) {
      error.value = err;
    } finally {
      submitting.value = false;
    }
  }

  /** 软删除指定优惠券模板。 */
  async function handleDelete(row: AdminCoupon) {
    await runWithConfirm({
      message: `确认软删除优惠券「${row.name}」吗？已发放的历史持券不受影响。`,
      title: '删除确认',
      action: async () => {
        await api.deleteCoupon(row.id);
      },
      successMessage: '已删除',
      onSuccess: loadCurrentTab,
      errorRef: error,
    });
  }

  /** 打开定向派发优惠券弹窗。 */
  function openGrantDialog(row: AdminCoupon) {
    grantTargetCoupon.value = row;
    grantUserId.value = 1;
    grantDialogVisible.value = true;
  }

  /** 执行管理员定向发券。 */
  async function submitGrant() {
    if (!grantTargetCoupon.value) return;
    granting.value = true;
    error.value = null;
    try {
      await api.grantCoupon(grantTargetCoupon.value.id, { userId: grantUserId.value });
      ElMessage.success('已派发至目标用户');
      grantDialogVisible.value = false;
      await loadCurrentTab();
    } catch (err) {
      error.value = err;
    } finally {
      granting.value = false;
    }
  }

  /** 紧急作废单张未使用的用户优惠券。 */
  async function handleRevokeUserCoupon(row: AdminUserCoupon) {
    await runWithConfirm({
      message: `确认作废用户 #${row.userId} 的优惠券「${row.couponName}」吗？`,
      title: '作废确认',
      action: async () => {
        await api.revokeUserCoupon(row.id);
      },
      successMessage: '已作废',
      onSuccess: loadCurrentTab,
      errorRef: error,
    });
  }

  watch(
    () => [productStore.currentProductKey, activeTab.value],
    () => {
      void loadCurrentTab();
    },
  );
  onMounted(() => {
    void loadCurrentTab();
  });

  return {
    session,
    productStore,
    activeTab,
    loading,
    error,
    keyword,
    coupons,
    couponsTotal,
    couponsPage,
    userCoupons,
    userCouponsTotal,
    userCouponsPage,
    filterUserId,
    usages,
    usagesTotal,
    usagesPage,
    filterOrderNo,
    dialogVisible,
    editingId,
    submitting,
    form,
    grantDialogVisible,
    grantTargetCoupon,
    grantUserId,
    granting,
    loadCurrentTab,
    openCreateDialog,
    openEditDialog,
    submitForm,
    handleDelete,
    openGrantDialog,
    submitGrant,
    handleRevokeUserCoupon,
  };
}
