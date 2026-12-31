/**
 * 模块说明：管理后台短信发送记录页面组合式逻辑（支持多维筛选、脱敏展示、产品切换自动刷新及签名与模板覆盖弹窗）。
 */
import { ElMessage } from 'element-plus';
import { computed, onMounted, reactive, ref, watch } from 'vue';
import type {
  AdminProductSmsSettingDetail,
  AdminSmsLogItem,
  AdminSmsProvider,
  AdminSmsScene,
  AdminSmsSendStatus,
} from '@project/api-client';
import { useAdminApi } from '../../app/services';
import { useAdminSessionStore } from '../auth/session';
import { useAdminProductStore } from '../product/product-store';

/** 返回短信发送状态对应的中文文案与标签颜色类型。 */
export function resolveSmsStatusView(status: AdminSmsSendStatus | number): {
  label: string;
  type: 'success' | 'warning' | 'danger' | 'info';
} {
  if (status === 1) return { label: '发送成功', type: 'success' };
  if (status === 2) return { label: '重试中', type: 'warning' };
  if (status === 3) return { label: '发送失败', type: 'danger' };
  return { label: `未知(${status})`, type: 'info' };
}

/** 返回短信业务场景对应的中文标签。 */
export function formatSmsSceneLabel(scene: string): string {
  if (scene === 'login') return '手机号登录';
  if (scene === 'bind') return '绑定手机号';
  return scene || '-';
}

/** 返回短信通道标识对应的中文名称。 */
export function formatSmsProviderLabel(provider: string): string {
  if (provider === 'aliyun') return '阿里云短信';
  if (provider === 'tencent') return '腾讯云短信';
  if (provider === 'log') return '日志桩 (log)';
  return provider || '-';
}

/** 组装短信记录分页查询、筛选重置、产品切换监听及产品级签名/模板覆盖弹窗状态与动作。 */
export function useSmsLogsPage() {
  const adminApi = useAdminApi();
  const session = useAdminSessionStore();
  const productStore = useAdminProductStore();

  const loading = ref(false);
  const error = ref<unknown>(null);
  const logs = ref<AdminSmsLogItem[]>([]);
  const total = ref(0);
  const page = ref(1);
  const pageSize = ref(20);

  const filter = reactive({
    phone: '',
    scene: '' as '' | AdminSmsScene,
    status: undefined as AdminSmsSendStatus | undefined,
    provider: '' as '' | AdminSmsProvider,
    messageId: '',
    dateRange: [] as string[],
  });

  const settingVisible = ref(false);
  const settingLoading = ref(false);
  const settingSubmitting = ref(false);
  const settingDetail = ref<AdminProductSmsSettingDetail | null>(null);
  const settingForm = reactive({
    signName: '',
    loginSignName: '',
    loginTemplateId: '',
    bindSignName: '',
    bindTemplateId: '',
  });

  const canReadSetting = computed(() => session.hasPermissions(['product.setting.read']));
  const canUpdateSetting = computed(() => session.hasPermissions(['product.setting.update']));

  const previewEffective = computed(() => {
    const global = settingDetail.value?.global;
    const gSign = global?.signName ?? '';
    const gLoginSign = global?.scenes.login.signName ?? '';
    const gLoginTpl = global?.scenes.login.templateId ?? '';
    const gBindSign = global?.scenes.bind.signName ?? '';
    const gBindTpl = global?.scenes.bind.templateId ?? '';
    const pSign = settingForm.signName.trim();
    return {
      loginSign: settingForm.loginSignName.trim() || pSign || gLoginSign || gSign,
      loginTemplateId: settingForm.loginTemplateId.trim() || gLoginTpl,
      bindSign: settingForm.bindSignName.trim() || pSign || gBindSign || gSign,
      bindTemplateId: settingForm.bindTemplateId.trim() || gBindTpl,
    };
  });

  /** 按当前筛选条件与分页参数拉取当前产品的脱敏短信发送记录。 */
  async function loadLogs() {
    if (!productStore.currentProductKey) {
      logs.value = [];
      total.value = 0;
      return;
    }
    loading.value = true;
    error.value = null;
    try {
      const [startAt, endAt] = filter.dateRange ?? [];
      const res = await adminApi.listSmsLogs({
        phone: filter.phone.trim() || undefined,
        scene: filter.scene || undefined,
        status: filter.status,
        provider: filter.provider || undefined,
        messageId: filter.messageId.trim() || undefined,
        startAt: startAt || undefined,
        endAt: endAt || undefined,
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

  /** 执行条件搜索并重置页码到第 1 页。 */
  async function handleSearch() {
    page.value = 1;
    await loadLogs();
  }

  /** 清空全部筛选条件并重新加载第 1 页记录。 */
  async function handleReset() {
    filter.phone = '';
    filter.scene = '';
    filter.status = undefined;
    filter.provider = '';
    filter.messageId = '';
    filter.dateRange = [];
    page.value = 1;
    await loadLogs();
  }

  /** 翻页后重新加载对应页码的短信发送记录。 */
  async function handlePageChange(nextPage: number) {
    page.value = nextPage;
    await loadLogs();
  }

  /** 打开产品级短信签名与场景模板覆盖设置弹窗并拉取最新配置。 */
  async function openSettingDialog() {
    if (!productStore.currentProductKey) return;
    settingVisible.value = true;
    settingLoading.value = true;
    error.value = null;
    try {
      const detail = await adminApi.getProductSmsSetting();
      applySettingDetail(detail);
    } catch (err) {
      error.value = err;
      settingVisible.value = false;
    } finally {
      settingLoading.value = false;
    }
  }

  /** 将服务端返回的短信配置详情回填到表单与只读全局视图中。 */
  function applySettingDetail(detail: AdminProductSmsSettingDetail) {
    settingDetail.value = detail;
    settingForm.signName = detail.product.signName;
    settingForm.loginSignName = detail.product.scenes.login.signName;
    settingForm.loginTemplateId = detail.product.scenes.login.templateId;
    settingForm.bindSignName = detail.product.scenes.bind.signName;
    settingForm.bindTemplateId = detail.product.scenes.bind.templateId;
  }

  /** 提交产品级短信签名与场景模板覆盖，空字符串自动清除覆盖并回退全局默认。 */
  async function submitSetting() {
    if (!canUpdateSetting.value) return;
    settingSubmitting.value = true;
    error.value = null;
    try {
      const saved = await adminApi.updateProductSmsSetting({
        signName: settingForm.signName.trim(),
        scenes: {
          login: {
            signName: settingForm.loginSignName.trim(),
            templateId: settingForm.loginTemplateId.trim(),
          },
          bind: {
            signName: settingForm.bindSignName.trim(),
            templateId: settingForm.bindTemplateId.trim(),
          },
        },
      });
      applySettingDetail(saved);
      settingVisible.value = false;
      ElMessage.success('产品短信签名与模板配置已保存');
    } catch (err) {
      error.value = err;
    } finally {
      settingSubmitting.value = false;
    }
  }

  watch(
    () => productStore.currentProductKey,
    () => {
      settingVisible.value = false;
      settingDetail.value = null;
      page.value = 1;
      void loadLogs();
    },
  );

  onMounted(() => {
    void loadLogs();
  });

  return {
    productStore,
    loading,
    error,
    logs,
    total,
    page,
    pageSize,
    filter,
    settingVisible,
    settingLoading,
    settingSubmitting,
    settingDetail,
    settingForm,
    canReadSetting,
    canUpdateSetting,
    previewEffective,
    loadLogs,
    handleSearch,
    handleReset,
    handlePageChange,
    openSettingDialog,
    submitSetting,
    resolveSmsStatusView,
    formatSmsSceneLabel,
    formatSmsProviderLabel,
  };
}
