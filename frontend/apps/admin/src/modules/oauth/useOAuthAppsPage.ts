/**
 * 模块说明：管理端第三方开放平台主体与全局应用账号池页面的响应式状态与增删改逻辑。
 */
import { computed, reactive, ref } from 'vue';
import { ElMessage, ElMessageBox } from 'element-plus';
import type {
  OAuthApp,
  OAuthAppTypeInt,
  OAuthProviderInt,
  OAuthStatus,
  OAuthSubject,
  OAuthWeChatMPScope,
} from '@project/api-client';
import { useAdminApi } from '../../app/services';
import { useAdminSessionStore } from '../auth/session';

export const OAUTH_PROVIDER_OPTIONS: ReadonlyArray<{ value: OAuthProviderInt; label: string }> = [
  { value: 1, label: '微信' },
  { value: 2, label: 'QQ' },
  { value: 3, label: '抖音' },
  { value: 4, label: '快手' },
];

export const OAUTH_APP_TYPE_OPTIONS: ReadonlyArray<{ value: OAuthAppTypeInt; label: string }> = [
  { value: 1, label: 'PC网站扫码 (web)' },
  { value: 2, label: '公众号H5网页 (mp)' },
  { value: 3, label: '原生移动App (native 预留)' },
  { value: 4, label: '小程序 (miniapp)' },
  { value: 5, label: '小游戏 (minigame 预留)' },
];

/** 管理第三方开放平台主体与全局应用账号池的数据加载、弹窗表单与增删改操作。 */
export function useOAuthAppsPage() {
  const api = useAdminApi();
  const session = useAdminSessionStore();

  const activeTab = ref<'apps' | 'subjects'>('apps');
  const loading = ref(false);
  const submitting = ref(false);
  const error = ref<unknown>(null);

  const subjects = ref<OAuthSubject[]>([]);
  const apps = ref<OAuthApp[]>([]);
  const filterProvider = ref<OAuthProviderInt | undefined>(undefined);
  const filterKeyword = ref('');

  const subjectDialogVisible = ref(false);
  const editingSubjectId = ref<number | null>(null);
  const subjectForm = reactive({
    provider: 1 as OAuthProviderInt,
    name: '',
    status: 1 as OAuthStatus,
    remark: '',
  });

  const appDialogVisible = ref(false);
  const editingAppId = ref<number | null>(null);
  const appForm = reactive({
    provider: 1 as OAuthProviderInt,
    appType: 1 as OAuthAppTypeInt,
    subjectId: null as number | null,
    name: '',
    appId: '',
    appSecret: '',
    redirectUri: '',
    mpAuthScope: 'snsapi_userinfo' as OAuthWeChatMPScope,
    unionIdEnabled: true,
    status: 1 as OAuthStatus,
    remark: '',
  });

  const canCreate = computed(() => session.hasPermissions(['system.oauth-app.create']));
  const canUpdate = computed(() => session.hasPermissions(['system.oauth-app.update']));
  const canDelete = computed(() => session.hasPermissions(['system.oauth-app.delete']));

  const matchingSubjects = computed(() =>
    subjects.value.filter((item) => item.provider === appForm.provider),
  );

  const needsRedirectUri = computed(() => appForm.appType === 1 || appForm.appType === 2);

  /** 并行加载开放平台主体列表与全局应用账号池列表。 */
  async function loadAll() {
    loading.value = true;
    error.value = null;
    try {
      const keyword = filterKeyword.value.trim() || undefined;
      const [subjectList, appList] = await Promise.all([
        api.listOAuthSubjects({ provider: filterProvider.value, keyword }),
        api.listOAuthApps({ provider: filterProvider.value, keyword }),
      ]);
      subjects.value = subjectList;
      apps.value = appList;
    } catch (err) {
      error.value = err;
    } finally {
      loading.value = false;
    }
  }

  /** 打开新建开放平台主体弹窗并初始化表单。 */
  function openCreateSubject() {
    editingSubjectId.value = null;
    subjectForm.provider = filterProvider.value ?? 1;
    subjectForm.name = '';
    subjectForm.status = 1;
    subjectForm.remark = '';
    subjectDialogVisible.value = true;
  }

  /** 打开编辑开放平台主体弹窗并回填当前记录。 */
  function openEditSubject(row: OAuthSubject) {
    editingSubjectId.value = row.id;
    subjectForm.provider = row.provider;
    subjectForm.name = row.name;
    subjectForm.status = row.status;
    subjectForm.remark = row.remark;
    subjectDialogVisible.value = true;
  }

  /** 提交新建或编辑开放平台主体表单。 */
  async function submitSubject() {
    if (!subjectForm.name.trim()) {
      ElMessage.warning('请填写主体名称');
      return;
    }
    submitting.value = true;
    try {
      if (editingSubjectId.value === null) {
        await api.createOAuthSubject({
          provider: subjectForm.provider,
          name: subjectForm.name.trim(),
          status: subjectForm.status,
          remark: subjectForm.remark.trim(),
        });
        ElMessage.success('开放平台主体已创建');
      } else {
        await api.updateOAuthSubject(editingSubjectId.value, {
          name: subjectForm.name.trim(),
          status: subjectForm.status,
          remark: subjectForm.remark.trim(),
        });
        ElMessage.success('开放平台主体已更新');
      }
      subjectDialogVisible.value = false;
      await loadAll();
    } catch (err) {
      error.value = err;
    } finally {
      submitting.value = false;
    }
  }

  /** 二次确认后删除未被应用引用的开放平台主体。 */
  async function removeSubject(row: OAuthSubject) {
    try {
      await ElMessageBox.confirm(`确认删除开放平台主体「${row.name}」吗？`, '删除主体', {
        type: 'warning',
      });
    } catch {
      return;
    }
    try {
      await api.deleteOAuthSubject(row.id);
      ElMessage.success('主体已删除');
      await loadAll();
    } catch (err) {
      error.value = err;
    }
  }

  /** 打开新建第三方应用账号弹窗并重置表单。 */
  function openCreateApp() {
    editingAppId.value = null;
    appForm.provider = filterProvider.value ?? 1;
    appForm.appType = 1;
    appForm.subjectId = null;
    appForm.name = '';
    appForm.appId = '';
    appForm.appSecret = '';
    appForm.redirectUri = '';
    appForm.mpAuthScope = 'snsapi_userinfo';
    appForm.unionIdEnabled = true;
    appForm.status = 1;
    appForm.remark = '';
    appDialogVisible.value = true;
  }

  /** 打开编辑第三方应用账号弹窗并回填脱敏后的配置项（密钥留空表示不变）。 */
  function openEditApp(row: OAuthApp) {
    editingAppId.value = row.id;
    appForm.provider = row.provider;
    appForm.appType = row.appType;
    appForm.subjectId = row.subjectId ?? null;
    appForm.name = row.name;
    appForm.appId = row.appId;
    appForm.appSecret = '';
    appForm.redirectUri = row.config.redirectUri ?? '';
    appForm.mpAuthScope = row.config.mpAuthScope ?? 'snsapi_userinfo';
    appForm.unionIdEnabled = row.config.unionIdEnabled ?? true;
    appForm.status = row.status;
    appForm.remark = row.remark;
    appDialogVisible.value = true;
  }

  /** 提交新建或编辑第三方应用账号表单。 */
  async function submitApp() {
    if (!appForm.name.trim() || !appForm.appId.trim()) {
      ElMessage.warning('请填写应用名称与 AppID');
      return;
    }
    if (editingAppId.value === null && !appForm.appSecret.trim()) {
      ElMessage.warning('新建应用必须填写 AppSecret');
      return;
    }
    submitting.value = true;
    try {
      const configPayload = {
        appSecret: appForm.appSecret.trim() || undefined,
        redirectUri: needsRedirectUri.value ? appForm.redirectUri.trim() : '',
        mpAuthScope:
          appForm.provider === 1 && appForm.appType === 2 ? appForm.mpAuthScope : undefined,
        unionIdEnabled: appForm.provider === 2 ? appForm.unionIdEnabled : undefined,
      };
      if (editingAppId.value === null) {
        await api.createOAuthApp({
          provider: appForm.provider,
          appType: appForm.appType,
          subjectId: appForm.subjectId,
          name: appForm.name.trim(),
          appId: appForm.appId.trim(),
          config: configPayload,
          status: appForm.status,
          remark: appForm.remark.trim(),
        });
        ElMessage.success('第三方应用账号已创建');
      } else {
        await api.updateOAuthApp(editingAppId.value, {
          subjectId: appForm.subjectId,
          clearSubject: appForm.subjectId === null,
          name: appForm.name.trim(),
          appId: appForm.appId.trim(),
          config: configPayload,
          status: appForm.status,
          remark: appForm.remark.trim(),
        });
        ElMessage.success('第三方应用账号已更新');
      }
      appDialogVisible.value = false;
      await loadAll();
    } catch (err) {
      error.value = err;
    } finally {
      submitting.value = false;
    }
  }

  /** 二次确认后删除未被产品引用的第三方应用账号。 */
  async function removeApp(row: OAuthApp) {
    try {
      await ElMessageBox.confirm(`确认删除第三方应用「${row.name}」吗？`, '删除应用', {
        type: 'warning',
      });
    } catch {
      return;
    }
    try {
      await api.deleteOAuthApp(row.id);
      ElMessage.success('第三方应用已删除');
      await loadAll();
    } catch (err) {
      error.value = err;
    }
  }

  return {
    activeTab,
    loading,
    submitting,
    error,
    subjects,
    apps,
    filterProvider,
    filterKeyword,
    subjectDialogVisible,
    editingSubjectId,
    subjectForm,
    appDialogVisible,
    editingAppId,
    appForm,
    canCreate,
    canUpdate,
    canDelete,
    matchingSubjects,
    needsRedirectUri,
    loadAll,
    openCreateSubject,
    openEditSubject,
    submitSubject,
    removeSubject,
    openCreateApp,
    openEditApp,
    submitApp,
    removeApp,
  };
}
