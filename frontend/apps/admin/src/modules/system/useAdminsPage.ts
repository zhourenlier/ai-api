/**
 * 模块说明：管理员管理页组合式状态与增删改查逻辑。
 */
import { computed, ref } from 'vue';
import { ElMessageBox } from 'element-plus';
import type { AdminClient, Admin, AdminStatus, GroupReference } from '@project/api-client';
import { ADMIN_ACTION_PERMISSIONS } from '../../navigation/admin-navigation';
import { useAdminApi } from '../../app/services';
import { ADMIN_STATUS } from '../../shared/status';
import { runWithConfirm } from '../../shared/useConfirmMutation';
import { useAdminSessionStore, type AdminSessionStore } from '../auth/session';

interface AdminForm {
  displayName: string;
  groupIds: number[];
  password: string;
  status: AdminStatus;
  username: string;
}

export function useAdminsPage(
  api: AdminClient = useAdminApi(),
  session: AdminSessionStore = useAdminSessionStore(),
) {
  const admins = ref<Admin[]>([]);
  const groups = ref<GroupReference[]>([]);
  const loading = ref(false);
  const error = ref<unknown>(null);
  const dialogVisible = ref(false);
  const saving = ref(false);
  const editing = ref<Admin | null>(null);
  const page = ref(1);
  const pageSize = 20;
  const total = ref(0);
  const usernameFilter = ref('');
  const statusFilter = ref<AdminStatus | undefined>(undefined);
  const formError = ref('');
  const form = ref<AdminForm>(emptyForm());

  const canCreate = computed(() => session.hasPermissions(ADMIN_ACTION_PERMISSIONS.createAdmin));
  const canUpdate = computed(() => session.hasPermissions(ADMIN_ACTION_PERMISSIONS.updateAdmin));
  const canResetPassword = computed(() =>
    session.hasPermissions(ADMIN_ACTION_PERMISSIONS.resetAdminPassword),
  );
  const canDelete = computed(() => session.hasPermissions(ADMIN_ACTION_PERMISSIONS.deleteAdmin));
  const canLoadGroups = computed(() => canCreate.value || canUpdate.value);

  function emptyForm(): AdminForm {
    return {
      username: '',
      displayName: '',
      password: '',
      status: ADMIN_STATUS.ENABLED,
      groupIds: [],
    };
  }

  async function load() {
    loading.value = true;
    error.value = null;
    try {
      const query = {
        page: page.value,
        pageSize,
        username: usernameFilter.value.trim() || undefined,
        status: statusFilter.value,
      };
      const [adminPage, availableGroups] = await Promise.all([
        api.listAdmins(query),
        canLoadGroups.value ? api.listAdminGroups() : Promise.resolve([]),
      ]);
      admins.value = adminPage.items;
      total.value = adminPage.total;
      groups.value = availableGroups.map(({ id, isRoot, name }) => ({ id, isRoot, name }));
    } catch (cause) {
      error.value = cause;
    } finally {
      loading.value = false;
    }
  }

  function openCreateDialog() {
    if (!canCreate.value) return;
    editing.value = null;
    form.value = emptyForm();
    formError.value = '';
    dialogVisible.value = true;
  }

  function openEditDialog(admin: Admin) {
    if (admin.isRoot || !canUpdate.value) return;
    editing.value = admin;
    form.value = {
      username: admin.username,
      displayName: admin.displayName,
      password: '',
      status: admin.status === ADMIN_STATUS.DISABLED ? ADMIN_STATUS.DISABLED : ADMIN_STATUS.ENABLED,
      groupIds: [...admin.groupIds],
    };
    formError.value = '';
    dialogVisible.value = true;
  }

  function validateForm() {
    const displayName = form.value.displayName.trim();
    if (!displayName) return '请输入显示名称。';
    if (!editing.value && !form.value.username.trim()) return '请输入用户名。';
    if (!editing.value && form.value.password.length < 12) return '初始密码至少需要 12 位。';
    return '';
  }

  async function save() {
    const validationMessage = validateForm();
    if (validationMessage) {
      formError.value = validationMessage;
      return;
    }
    saving.value = true;
    formError.value = '';
    try {
      const payload = {
        displayName: form.value.displayName.trim(),
        status: form.value.status,
        groupIds: [...form.value.groupIds],
      };
      if (editing.value) {
        await api.updateAdmin(editing.value.id, payload);
      } else {
        await api.createAdmin({
          ...payload,
          username: form.value.username.trim(),
          password: form.value.password,
        });
      }
      dialogVisible.value = false;
      await load();
    } catch (cause) {
      formError.value = cause instanceof Error ? cause.message : '保存失败，请稍后重试。';
    } finally {
      saving.value = false;
    }
  }

  async function remove(admin: Admin) {
    if (admin.isRoot || !canDelete.value) return;
    try {
      await api.deleteAdmin(admin.id);
      await load();
    } catch (cause) {
      error.value = cause;
    }
  }

  async function resetPassword(admin: Admin) {
    if (admin.isRoot || !canResetPassword.value) return;
    let password = '';
    try {
      const result = await ElMessageBox.prompt(
        '请输入至少 12 位的新密码。',
        `重置 ${admin.username} 的密码`,
        {
          inputType: 'password',
          inputValidator: (value) => value.length >= 12 || '密码至少需要 12 位。',
        },
      );
      password = result.value;
    } catch {
      return;
    }
    try {
      await api.resetAdminPassword(admin.id, { password });
    } catch (cause) {
      error.value = cause;
    }
  }

  async function resetTotp(admin: Admin) {
    if (admin.isRoot || !canResetPassword.value) return;
    await runWithConfirm({
      title: `重置 ${admin.username} 的 2FA`,
      message: '确认清除该管理员的谷歌验证器绑定？重置后对方可凭账号密码登录并重新绑定。',
      confirmButtonText: '确认重置',
      action: () => api.resetAdminTotp(admin.id).then(() => undefined),
      successMessage: `已重置 ${admin.username} 的 2FA 绑定`,
      onSuccess: load,
      errorRef: error,
    });
  }

  async function unlock(admin: Admin) {
    if (admin.isRoot || !canResetPassword.value) return;
    await runWithConfirm({
      title: `解锁 ${admin.username}`,
      message: '确认解除该管理员的登录失败锁定状态？',
      confirmButtonText: '确认解锁',
      action: () => api.unlockAdmin(admin.id).then(() => undefined),
      successMessage: `已解锁管理员 ${admin.username}`,
      onSuccess: load,
      errorRef: error,
    });
  }

  async function search() {
    page.value = 1;
    await load();
  }

  return {
    admins,
    groups,
    loading,
    error,
    dialogVisible,
    saving,
    editing,
    page,
    pageSize,
    total,
    usernameFilter,
    statusFilter,
    formError,
    form,
    canCreate,
    canUpdate,
    canResetPassword,
    canDelete,
    canLoadGroups,
    emptyForm,
    load,
    openCreateDialog,
    openEditDialog,
    validateForm,
    save,
    remove,
    resetPassword,
    resetTotp,
    unlock,
    search,
  };
}
