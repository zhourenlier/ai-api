/**
 * 模块说明：管理后台支付账号池与当前产品支付渠道设置页面逻辑 Composable。
 */
import { reactive, ref } from 'vue';
import { ElMessage } from 'element-plus';
import type {
  AdminPaymentAccount,
  AdminPaymentAccountOption,
  AdminPaymentAccountSaveInput,
  AdminProductPaymentChannelsView,
} from '@project/api-client';
import { useAdminApi } from '../../app/services';
import { runWithConfirm } from '../../shared/useConfirmMutation';

/** 创建支付账号池与产品支付渠道设置页的状态与业务方法集合。 */
export function usePaymentAccountsPage() {
  const adminClient = useAdminApi();
  const activeTab = ref<'accounts' | 'channels'>('accounts');
  const loading = ref(false);
  const saving = ref(false);
  const items = ref<AdminPaymentAccount[]>([]);
  const total = ref(0);
  const page = ref(1);
  const pageSize = ref(20);
  const keyword = ref('');
  const providerFilter = ref<number | undefined>(undefined);

  const dialogVisible = ref(false);
  const editingId = ref<number | null>(null);
  const form = reactive<AdminPaymentAccountSaveInput>({
    provider: 3,
    code: '',
    name: '',
    mchId: '',
    appId: '',
    signMode: 1,
    isSandbox: false,
    status: 1,
    remark: '',
    privateKey: '',
    alipayPublicKey: '',
    appCert: '',
    alipayPublicCert: '',
    alipayRootCert: '',
    wechatApiV3Key: '',
    wechatSerialNo: '',
    wechatPublicKeyId: '',
    wechatPublicKey: '',
    wechatPlatformCert: '',
    wechatMpSecret: '',
    wechatMiniAppSecret: '',
    wechatAppIds: { mp: '', miniapp: '', app: '', web: '' },
    notifyUrlOverride: '',
  });

  const channelLoading = ref(false);
  const channelSaving = ref(false);
  const alipayOptions = ref<AdminPaymentAccountOption[]>([]);
  const wechatOptions = ref<AdminPaymentAccountOption[]>([]);
  const channelView = ref<AdminProductPaymentChannelsView | null>(null);
  const channelForm = reactive({
    checkout_url_template: '{common_url}/pay/{product_key}/{order_no}',
    alipayEnabled: false,
    alipayDefaultCode: '',
    alipayNotifyTemplate: '{common_url}/webhooks/alipay/notify/{account_code}',
    wechatEnabled: false,
    wechatDefaultCode: '',
    wechatNotifyTemplate: '{common_url}/webhooks/wechat/notify/{account_code}',
  });

  /** 分页加载平台级全局支付账号列表。 */
  async function loadAccounts() {
    loading.value = true;
    try {
      const res = await adminClient.listPaymentAccounts({
        page: page.value,
        pageSize: pageSize.value,
        provider: providerFilter.value,
        keyword: keyword.value.trim() || undefined,
      });
      items.value = res.items ?? [];
      total.value = res.total ?? 0;
    } finally {
      loading.value = false;
    }
  }

  /** 打开新建支付账号弹窗并重置表单。 */
  function openCreate() {
    editingId.value = null;
    Object.assign(form, {
      provider: 3,
      code: '',
      name: '',
      mchId: '',
      appId: '',
      signMode: 1,
      isSandbox: false,
      status: 1,
      remark: '',
      privateKey: '',
      alipayPublicKey: '',
      appCert: '',
      alipayPublicCert: '',
      alipayRootCert: '',
      wechatApiV3Key: '',
      wechatSerialNo: '',
      wechatPublicKeyId: '',
      wechatPublicKey: '',
      wechatPlatformCert: '',
      wechatMpSecret: '',
      wechatMiniAppSecret: '',
      wechatAppIds: { mp: '', miniapp: '', app: '', web: '' },
      notifyUrlOverride: '',
    });
    dialogVisible.value = true;
  }

  /** 打开编辑支付账号弹窗（敏感私钥/证书留空表示不修改原密文）。 */
  function openEdit(row: AdminPaymentAccount) {
    editingId.value = row.id;
    Object.assign(form, {
      provider: row.provider,
      code: row.code,
      name: row.name,
      mchId: row.mchId ?? '',
      appId: row.appId ?? '',
      signMode: row.signMode,
      isSandbox: row.isSandbox,
      status: row.status,
      remark: row.remark ?? '',
      privateKey: '',
      alipayPublicKey: '',
      appCert: '',
      alipayPublicCert: '',
      alipayRootCert: '',
      wechatApiV3Key: '',
      wechatSerialNo: row.wechatSerialNo ?? '',
      wechatPublicKeyId: row.wechatPublicKeyId ?? '',
      wechatPublicKey: '',
      wechatPlatformCert: '',
      wechatMpSecret: '',
      wechatMiniAppSecret: '',
      wechatAppIds: {
        mp: row.wechatAppIds?.mp ?? '',
        miniapp: row.wechatAppIds?.miniapp ?? '',
        app: row.wechatAppIds?.app ?? '',
        web: row.wechatAppIds?.web ?? '',
      },
      notifyUrlOverride: row.notifyUrlOverride ?? '',
    });
    dialogVisible.value = true;
  }

  /** 提交保存新建或编辑的支付账号。 */
  async function submitAccount() {
    saving.value = true;
    try {
      if (editingId.value) {
        await adminClient.updatePaymentAccount(editingId.value, { ...form });
        ElMessage.success('支付账号已更新');
      } else {
        await adminClient.createPaymentAccount({ ...form });
        ElMessage.success('支付账号已创建');
      }
      dialogVisible.value = false;
      await loadAccounts();
    } finally {
      saving.value = false;
    }
  }

  /** 删除指定支付账号。 */
  async function removeAccount(row: AdminPaymentAccount) {
    await runWithConfirm({
      message: `确认删除支付账号「${row.name} (${row.code})」吗？`,
      title: '删除确认',
      action: async () => {
        await adminClient.deletePaymentAccount(row.id);
      },
      successMessage: '已删除支付账号',
      onSuccess: loadAccounts,
    });
  }

  /** 加载当前产品的支付渠道设置与可用支付宝/微信账号选项。 */
  async function loadProductChannels() {
    channelLoading.value = true;
    try {
      const [aliOpts, wxOpts, view] = await Promise.all([
        adminClient.listPaymentAccountOptions(3),
        adminClient.listPaymentAccountOptions(2),
        adminClient.getProductPaymentChannels(),
      ]);
      alipayOptions.value = aliOpts.items ?? [];
      wechatOptions.value = wxOpts.items ?? [];
      channelView.value = view;
      channelForm.checkout_url_template =
        view.setting.checkout_url_template ?? '{common_url}/pay/{product_key}/{order_no}';
      channelForm.alipayEnabled = Boolean(view.setting.alipay?.enabled);
      channelForm.alipayDefaultCode = view.setting.alipay?.default_account_code ?? '';
      channelForm.alipayNotifyTemplate =
        view.setting.alipay?.notify_url_template ??
        '{common_url}/webhooks/alipay/notify/{account_code}';
      channelForm.wechatEnabled = Boolean(view.setting.wechat?.enabled);
      channelForm.wechatDefaultCode = view.setting.wechat?.default_account_code ?? '';
      channelForm.wechatNotifyTemplate =
        view.setting.wechat?.notify_url_template ??
        '{common_url}/webhooks/wechat/notify/{account_code}';
    } finally {
      channelLoading.value = false;
    }
  }

  /** 保存当前产品的支付渠道默认收单配置。 */
  async function saveProductChannels() {
    channelSaving.value = true;
    try {
      const view = await adminClient.updateProductPaymentChannels({
        checkout_url_template: channelForm.checkout_url_template,
        alipay: {
          enabled: channelForm.alipayEnabled,
          default_account_code: channelForm.alipayDefaultCode,
          notify_url_template: channelForm.alipayNotifyTemplate,
        },
        wechat: {
          enabled: channelForm.wechatEnabled,
          default_account_code: channelForm.wechatDefaultCode,
          notify_url_template: channelForm.wechatNotifyTemplate,
        },
      });
      channelView.value = view;
      ElMessage.success('产品支付渠道设置已保存');
    } finally {
      channelSaving.value = false;
    }
  }

  return {
    activeTab,
    loading,
    saving,
    items,
    total,
    page,
    pageSize,
    keyword,
    providerFilter,
    dialogVisible,
    editingId,
    form,
    channelLoading,
    channelSaving,
    alipayOptions,
    wechatOptions,
    channelView,
    channelForm,
    loadAccounts,
    openCreate,
    openEdit,
    submitAccount,
    removeAccount,
    loadProductChannels,
    saveProductChannels,
  };
}
