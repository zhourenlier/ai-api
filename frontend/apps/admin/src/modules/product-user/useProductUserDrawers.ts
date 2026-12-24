/**
 * 模块说明：产品用户管理页面的抽屉与认证设置 Composable，封装注册/设备设置弹窗、操作日志抽屉与在线设备强制下线抽屉。
 */
import { reactive, ref, type Ref } from 'vue';
import { ElMessage, ElMessageBox } from 'element-plus';
import type {
  AdminClient,
  ProductAuthSetting,
  ProductUser,
  ProductUserOperationLog,
  ProductUserSession,
} from '@project/api-client';

/** 组装产品认证设置弹窗、用户操作日志抽屉与在线设备会话抽屉的状态与方法。 */
export function useProductUserDrawers(api: AdminClient, error: Ref<unknown>) {
  const settingDialogVisible = ref(false);
  const settingLoading = ref(false);
  const settingForm = reactive<ProductAuthSetting>({
    passwordRegisterEnabled: true,
    passwordLoginEnabled: true,
    maxDevices: 3,
  });

  const logsDrawerVisible = ref(false);
  const logsLoading = ref(false);
  const logsTargetUser = ref<ProductUser | null>(null);
  const logsItems = ref<ProductUserOperationLog[]>([]);
  const logsNextCursor = ref(0);
  const logsHasMore = ref(false);

  const sessionsDrawerVisible = ref(false);
  const sessionsLoading = ref(false);
  const sessionsTargetUser = ref<ProductUser | null>(null);
  const sessionsActiveOnly = ref(true);
  const sessionsItems = ref<ProductUserSession[]>([]);

  /** 打开当前产品的认证开关与最大在线设备数设置弹窗。 */
  async function openSettingDialog() {
    settingDialogVisible.value = true;
    settingLoading.value = true;
    try {
      const loaded = await api.getProductAuthSetting();
      settingForm.passwordRegisterEnabled = loaded.passwordRegisterEnabled;
      settingForm.passwordLoginEnabled = loaded.passwordLoginEnabled;
      settingForm.maxDevices = loaded.maxDevices;
    } catch (err) {
      error.value = err;
    } finally {
      settingLoading.value = false;
    }
  }

  /** 保存当前产品的注册/登录开关与设备上限配置。 */
  async function saveAuthSetting() {
    settingLoading.value = true;
    try {
      await api.updateProductAuthSetting({
        passwordRegisterEnabled: settingForm.passwordRegisterEnabled,
        passwordLoginEnabled: settingForm.passwordLoginEnabled,
        maxDevices: settingForm.maxDevices,
      });
      ElMessage.success('产品用户认证设置已更新');
      settingDialogVisible.value = false;
    } catch (err) {
      error.value = err;
    } finally {
      settingLoading.value = false;
    }
  }

  /** 打开指定用户的操作日志抽屉并加载首批记录。 */
  async function openLogsDrawer(row: ProductUser) {
    logsTargetUser.value = row;
    logsItems.value = [];
    logsNextCursor.value = 0;
    logsHasMore.value = false;
    logsDrawerVisible.value = true;
    await loadMoreLogs();
  }

  /** 游标加载更多操作日志。 */
  async function loadMoreLogs() {
    if (!logsTargetUser.value) return;
    logsLoading.value = true;
    try {
      const res = await api.listProductUserOperationLogs(logsTargetUser.value.id, {
        cursor: logsNextCursor.value || undefined,
        limit: 20,
      });
      logsItems.value = [...logsItems.value, ...res.items];
      logsNextCursor.value = res.nextCursor;
      logsHasMore.value = res.hasMore;
    } catch (err) {
      error.value = err;
    } finally {
      logsLoading.value = false;
    }
  }

  /** 打开指定用户的在线设备与登录会话抽屉。 */
  async function openSessionsDrawer(row: ProductUser) {
    sessionsTargetUser.value = row;
    sessionsActiveOnly.value = true;
    sessionsDrawerVisible.value = true;
    await loadSessions();
  }

  /** 加载指定用户的在线或历史登录会话列表。 */
  async function loadSessions() {
    if (!sessionsTargetUser.value) return;
    sessionsLoading.value = true;
    try {
      const res = await api.listProductUserSessions(sessionsTargetUser.value.id, {
        page: 1,
        pageSize: 50,
        active: sessionsActiveOnly.value,
      });
      sessionsItems.value = res.items;
    } catch (err) {
      error.value = err;
    } finally {
      sessionsLoading.value = false;
    }
  }

  /** 强制下线指定用户的单台或全部在线设备。 */
  async function revokeSessions(sessionId?: string) {
    if (!sessionsTargetUser.value) return;
    try {
      await ElMessageBox.confirm(
        sessionId ? '确定强制下线该台设备吗？' : '确定强制下线该用户的全部在线设备吗？',
        '强制下线',
        { type: 'warning' },
      );
      await api.revokeProductUserSessions(
        sessionsTargetUser.value.id,
        sessionId ? { sessionId } : {},
      );
      ElMessage.success('设备已强制下线');
      await loadSessions();
    } catch (err) {
      if (err !== 'cancel' && err !== 'close') error.value = err;
    }
  }

  return {
    settingDialogVisible,
    settingLoading,
    settingForm,
    logsDrawerVisible,
    logsLoading,
    logsTargetUser,
    logsItems,
    logsHasMore,
    sessionsDrawerVisible,
    sessionsLoading,
    sessionsTargetUser,
    sessionsActiveOnly,
    sessionsItems,
    openSettingDialog,
    saveAuthSetting,
    openLogsDrawer,
    loadMoreLogs,
    openSessionsDrawer,
    loadSessions,
    revokeSessions,
  };
}
