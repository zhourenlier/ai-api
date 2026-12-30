/**
 * 模块说明：管理后台会员授权账本与实时会员状态管理组合式逻辑。
 */
import { ElMessage } from 'element-plus';
import { onMounted, reactive, ref, watch } from 'vue';
import type {
  AdminMembershipGrant,
  AdminMembershipGrantInput,
  AdminUserMembership,
} from '@project/api-client';
import { useAdminApi } from '../../app/services';
import { parseOptionalPositiveInt } from '../../shared/number-input';
import { runWithPrompt } from '../../shared/useConfirmMutation';
import { useAdminSessionStore } from '../auth/session';
import { useAdminProductStore } from '../product/product-store';

/** 将数字会员版本 0~4 格式化为标准中文标签。 */
export function formatVersionLabel(version: number): string {
  const labels: Record<number, string> = {
    0: '非会员 (0)',
    1: '标准版 (1)',
    2: '高级版 (2)',
    3: '超级版 (3)',
    4: '旗舰版 (4)',
  };
  return labels[version] ?? `版本 ${version}`;
}

/** 管理端会员授权与实时状态页面逻辑。 */
export function useMembershipGrantsPage() {
  const api = useAdminApi();
  const session = useAdminSessionStore();
  const productStore = useAdminProductStore();

  const loading = ref(false);
  const error = ref<unknown>(null);
  const grants = ref<AdminMembershipGrant[]>([]);
  const total = ref(0);
  const page = ref(1);
  const filterUserId = ref('');
  const filterOrderNo = ref('');

  const lookupUserId = ref<number>(1);
  const userMembership = ref<AdminUserMembership | null>(null);

  const dialogVisible = ref(false);
  const submitting = ref(false);
  const form = reactive<AdminMembershipGrantInput>({
    userId: 1,
    version: 1,
    durationUnit: 'month',
    durationValue: 1,
    remark: '',
  });

  /** 加载会员授权账本分页列表。 */
  async function loadGrants() {
    if (!productStore.currentProductKey) return;
    loading.value = true;
    error.value = null;
    try {
      const res = await api.listMembershipGrants({
        page: page.value,
        pageSize: 20,
        userId: parseOptionalPositiveInt(filterUserId.value),
        orderNo: filterOrderNo.value.trim() || undefined,
      });
      grants.value = res.items;
      total.value = res.total;
    } catch (err) {
      error.value = err;
    } finally {
      loading.value = false;
    }
  }

  /** 按用户 ID 查询目标用户当前实时会员双态。 */
  async function lookupUserMembership() {
    if (!productStore.currentProductKey || lookupUserId.value <= 0) return;
    error.value = null;
    try {
      userMembership.value = await api.getUserMembership(lookupUserId.value);
    } catch (err) {
      error.value = err;
    }
  }

  /** 提交管理员手动授会员表单。 */
  async function submitGrant() {
    submitting.value = true;
    error.value = null;
    try {
      const res = await api.grantMembership({
        userId: form.userId,
        version: form.version,
        durationUnit: form.durationUnit,
        durationValue: form.durationUnit === 'lifetime' ? 0 : form.durationValue,
        remark: form.remark?.trim() || '',
      });
      userMembership.value = res.membership;
      lookupUserId.value = form.userId;
      dialogVisible.value = false;
      ElMessage.success('会员版本授权已生效');
      await loadGrants();
    } catch (err) {
      error.value = err;
    } finally {
      submitting.value = false;
    }
  }

  /** 撤销单条有效授权记录并重算用户会员状态。 */
  async function handleRevoke(row: AdminMembershipGrant) {
    await runWithPrompt({
      message: `确认撤销用户 #${row.userId} 的授权记录 #${row.id} 吗？系统将按剩余有效账本自动重算会员状态。`,
      title: '撤销授权',
      inputPlaceholder: '可选：填写撤销原因',
      action: async (remark) => {
        const updated = await api.revokeMembershipGrant(row.id, { remark: remark || '' });
        if (userMembership.value?.userId === row.userId) {
          userMembership.value = updated;
        }
      },
      successMessage: '授权已撤销并完成会员重算',
      onSuccess: loadGrants,
      errorRef: error,
    });
  }

  watch(
    () => productStore.currentProductKey,
    () => {
      userMembership.value = null;
      void loadGrants();
    },
  );
  onMounted(() => {
    void loadGrants();
  });

  return {
    session,
    productStore,
    loading,
    error,
    grants,
    total,
    page,
    filterUserId,
    filterOrderNo,
    lookupUserId,
    userMembership,
    dialogVisible,
    submitting,
    form,
    loadGrants,
    lookupUserMembership,
    submitGrant,
    handleRevoke,
  };
}
