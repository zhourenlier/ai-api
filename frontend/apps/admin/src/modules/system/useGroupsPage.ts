import { computed, ref } from 'vue';
import type { AdminClient, AdminGroup, Permission } from '@project/api-client';
import { useAdminApi } from '../../app/services';
import { ADMIN_ACTION_PERMISSIONS } from '../../navigation/admin-navigation';
import { useAdminSessionStore, type AdminSessionStore } from '../auth/session';

interface GroupForm {
  description: string;
  name: string;
  permissionCodes: string[];
}

export function useGroupsPage(
  api: AdminClient = useAdminApi(),
  session: AdminSessionStore = useAdminSessionStore(),
) {
  const groups = ref<AdminGroup[]>([]);
  const permissions = ref<Permission[]>([]);
  const permissionsLoaded = ref(false);
  const loading = ref(false);
  const loadingPermissions = ref(false);
  const error = ref<unknown>(null);
  const formError = ref('');
  const dialogVisible = ref(false);
  const saving = ref(false);
  const editing = ref<AdminGroup | null>(null);
  const form = ref<GroupForm>(emptyForm());

  const canCreate = computed(() =>
    session.hasPermissions(ADMIN_ACTION_PERMISSIONS.createAdminGroup),
  );
  const canUpdate = computed(() =>
    session.hasPermissions(ADMIN_ACTION_PERMISSIONS.updateAdminGroup),
  );
  const canDelete = computed(() =>
    session.hasPermissions(ADMIN_ACTION_PERMISSIONS.deleteAdminGroup),
  );
  const canManagePermissions = computed(() => canCreate.value || canUpdate.value);

  function emptyForm(): GroupForm {
    return { name: '', description: '', permissionCodes: [] };
  }

  async function load() {
    loading.value = true;
    error.value = null;
    try {
      groups.value = await api.listAdminGroups();
    } catch (cause) {
      error.value = cause;
    } finally {
      loading.value = false;
    }
  }

  async function ensurePermissions() {
    if (!canManagePermissions.value || permissionsLoaded.value || loadingPermissions.value) return;
    loadingPermissions.value = true;
    try {
      permissions.value = await api.listPermissions();
      permissionsLoaded.value = true;
    } catch (cause) {
      formError.value = cause instanceof Error ? cause.message : '加载权限目录失败，请稍后重试。';
    } finally {
      loadingPermissions.value = false;
    }
  }

  async function openDialog(group?: AdminGroup) {
    if (group ? group.isRoot || !canUpdate.value : !canCreate.value) return;
    editing.value = group ?? null;
    form.value = group
      ? {
          name: group.name,
          description: group.description,
          permissionCodes: [...group.permissionCodes],
        }
      : emptyForm();
    formError.value = '';
    dialogVisible.value = true;
    await ensurePermissions();
  }

  async function save() {
    if (!permissionsLoaded.value) {
      formError.value = '权限目录尚未加载，无法保存。';
      return;
    }
    if (!form.value.name.trim()) {
      formError.value = '请输入管理员组名称。';
      return;
    }
    saving.value = true;
    formError.value = '';
    try {
      const payload = {
        name: form.value.name.trim(),
        description: form.value.description.trim(),
        permissionCodes: [...form.value.permissionCodes],
      };
      if (editing.value) await api.updateAdminGroup(editing.value.id, payload);
      else await api.createAdminGroup(payload);
      dialogVisible.value = false;
      await load();
    } catch (cause) {
      formError.value = cause instanceof Error ? cause.message : '保存失败，请稍后重试。';
    } finally {
      saving.value = false;
    }
  }

  async function remove(group: AdminGroup) {
    if (group.isRoot || !canDelete.value) return;
    try {
      await api.deleteAdminGroup(group.id);
      await load();
    } catch (cause) {
      error.value = cause;
    }
  }

  return {
    groups,
    permissions,
    permissionsLoaded,
    loading,
    loadingPermissions,
    error,
    formError,
    dialogVisible,
    saving,
    editing,
    form,
    canCreate,
    canUpdate,
    canDelete,
    canManagePermissions,
    emptyForm,
    load,
    ensurePermissions,
    openDialog,
    save,
    remove,
  };
}
