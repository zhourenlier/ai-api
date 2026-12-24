/**
 * 模块说明：产品用户管理页面的业务逻辑 Composable，封装列表筛选、新建/编辑/重置密码/注销，并聚合抽屉与认证设置子模块。
 */
import { onMounted, reactive, ref, watch } from 'vue';
import { ElMessage, ElMessageBox } from 'element-plus';
import {
  formatRegisterWay,
  formatRevokeReason,
  formatUserOperationType,
  type ProductUser,
  type ProductUserStatus,
} from '@project/api-client';
import { useAdminApi } from '../../app/services';
import { PRODUCT_USER_STATUS } from '../../shared/status';
import { useAdminSessionStore } from '../auth/session';
import { useAdminProductStore } from '../product/product-store';
import { useProductUserDrawers } from './useProductUserDrawers';

export { formatRegisterWay, formatRevokeReason, formatUserOperationType };

/** 组装产品用户管理页面所需的全部状态与交互方法。 */
export function useProductUsersPage() {
  const api = useAdminApi();
  const session = useAdminSessionStore();
  const productStore = useAdminProductStore();

  const items = ref<ProductUser[]>([]);
  const total = ref(0);
  const page = ref(1);
  const pageSize = ref(20);
  const loading = ref(false);
  const error = ref<unknown>(null);

  const filters = reactive<{
    id: string;
    username: string;
    phone: string;
    email: string;
    status: ProductUserStatus | undefined;
  }>({
    id: '',
    username: '',
    phone: '',
    email: '',
    status: undefined,
  });

  const createDialogVisible = ref(false);
  const createSubmitting = ref(false);
  const createForm = reactive({
    username: '',
    password: '',
    nickname: '',
    avatar: '',
    phone: '',
    email: '',
    remark: '',
  });

  const editDialogVisible = ref(false);
  const editSubmitting = ref(false);
  const editTargetId = ref(0);
  const editForm = reactive<{
    username: string;
    nickname: string;
    avatar: string;
    phone: string;
    email: string;
    remark: string;
    status: ProductUserStatus;
  }>({
    username: '',
    nickname: '',
    avatar: '',
    phone: '',
    email: '',
    remark: '',
    status: PRODUCT_USER_STATUS.ENABLED,
  });

  const drawers = useProductUserDrawers(api, error);

  /** 按当前筛选条件分页加载产品用户列表。 */
  async function loadUsers(resetPage = false) {
    if (resetPage) page.value = 1;
    if (!productStore.currentProductKey) {
      items.value = [];
      total.value = 0;
      return;
    }
    loading.value = true;
    error.value = null;
    try {
      const parsedId = filters.id.trim() ? Number(filters.id.trim()) : undefined;
      const result = await api.listProductUsers({
        page: page.value,
        pageSize: pageSize.value,
        id: parsedId && Number.isInteger(parsedId) && parsedId > 0 ? parsedId : undefined,
        username: filters.username.trim() || undefined,
        phone: filters.phone.trim() || undefined,
        email: filters.email.trim() || undefined,
        status: filters.status,
      });
      items.value = result.items;
      total.value = result.total;
    } catch (err) {
      error.value = err;
    } finally {
      loading.value = false;
    }
  }

  /** 打开后台新建用户弹窗并重置表单。 */
  function openCreateDialog() {
    Object.assign(createForm, {
      username: '',
      password: '',
      nickname: '',
      avatar: '',
      phone: '',
      email: '',
      remark: '',
    });
    createDialogVisible.value = true;
  }

  /** 提交后台新建产品用户请求。 */
  async function submitCreateUser() {
    createSubmitting.value = true;
    error.value = null;
    try {
      await api.createProductUser({
        username: createForm.username.trim(),
        password: createForm.password,
        nickname: createForm.nickname.trim() || undefined,
        avatar: createForm.avatar.trim() || undefined,
        phone: createForm.phone.trim() || null,
        email: createForm.email.trim() || null,
        remark: createForm.remark.trim() || null,
        status: PRODUCT_USER_STATUS.ENABLED,
      });
      ElMessage.success('用户已创建');
      createDialogVisible.value = false;
      await loadUsers(true);
    } catch (err) {
      error.value = err;
    } finally {
      createSubmitting.value = false;
    }
  }

  /** 打开编辑用户资料弹窗并填充当前行数据。 */
  function openEditDialog(row: ProductUser) {
    editTargetId.value = row.id;
    editForm.username = row.username;
    editForm.nickname = row.nickname;
    editForm.avatar = row.avatar ?? '';
    editForm.phone = row.phone ?? '';
    editForm.email = row.email ?? '';
    editForm.remark = row.remark ?? '';
    editForm.status = row.status;
    editDialogVisible.value = true;
  }

  /** 提交编辑用户资料、手机号、邮箱、备注与状态请求。 */
  async function submitEditUser() {
    editSubmitting.value = true;
    error.value = null;
    try {
      await api.updateProductUser(editTargetId.value, {
        nickname: editForm.nickname.trim(),
        avatar: editForm.avatar.trim(),
        phone: editForm.phone.trim() || null,
        email: editForm.email.trim() || null,
        remark: editForm.remark.trim() || null,
        status: editForm.status,
      });
      ElMessage.success('用户信息已更新');
      editDialogVisible.value = false;
      await loadUsers();
    } catch (err) {
      error.value = err;
    } finally {
      editSubmitting.value = false;
    }
  }

  /** 弹出输入框重置用户密码并强制下线其全部在线设备。 */
  async function handleResetPassword(row: ProductUser) {
    try {
      const { value } = await ElMessageBox.prompt(
        `为用户 ${row.username} 设置新密码（8~128 位），重置后该用户所有设备将立即下线：`,
        '重置密码',
        { inputType: 'password', confirmButtonText: '确认重置', cancelButtonText: '取消' },
      );
      await api.resetProductUserPassword(row.id, { password: value });
      ElMessage.success('密码已重置，该用户所有设备已下线');
    } catch (err) {
      if (err !== 'cancel' && err !== 'close') error.value = err;
    }
  }

  /** 弹出确认框注销用户（清空唯一值、保留操作日志备份并踢下线）。 */
  async function handleCancelUser(row: ProductUser) {
    try {
      const { value } = await ElMessageBox.prompt(
        `确定注销用户 ${row.username}（ID: ${row.id}）？注销后将清空用户名/手机/邮箱并写入完整备份日志，操作不可恢复。可填写注销原因：`,
        '注销用户',
        {
          confirmButtonText: '确认注销',
          cancelButtonText: '取消',
          inputPlaceholder: '选填注销原因',
        },
      );
      await api.cancelProductUser(row.id, { reason: value?.trim() || undefined });
      ElMessage.success('用户已注销并保留备份记录');
      await loadUsers();
    } catch (err) {
      if (err !== 'cancel' && err !== 'close') error.value = err;
    }
  }

  watch(
    () => productStore.currentProductKey,
    () => {
      void loadUsers(true);
    },
  );

  onMounted(() => {
    void loadUsers(true);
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
    filters,
    createDialogVisible,
    createSubmitting,
    createForm,
    editDialogVisible,
    editSubmitting,
    editForm,
    ...drawers,
    loadUsers,
    openCreateDialog,
    submitCreateUser,
    openEditDialog,
    submitEditUser,
    handleResetPassword,
    handleCancelUser,
  };
}
