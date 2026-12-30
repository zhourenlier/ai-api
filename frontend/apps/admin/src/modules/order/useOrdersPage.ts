/**
 * 模块说明：管理后台订单、临时单、退款、滞留履约重推及异步回调配置监控组合式逻辑。
 */
import { ElMessage } from 'element-plus';
import { onMounted, reactive, ref, watch } from 'vue';
import type {
  AdminOrder,
  AdminOrderCallback,
  AdminOrderRefund,
  AdminTempOrder,
} from '@project/api-client';
import { useAdminApi } from '../../app/services';
import { formatMoneyCents } from '../../shared/format';
import { runWithConfirm, runWithPrompt } from '../../shared/useConfirmMutation';
import { useAdminSessionStore } from '../auth/session';
import { useAdminProductStore } from '../product/product-store';

/** 将整数分格式化为两位小数金额。 */
export function formatCents(cents: number, currency = 'CNY'): string {
  return formatMoneyCents(cents, currency);
}

/** 管理端订单、退款与外部回调监控页逻辑。 */
export function useOrdersPage() {
  const api = useAdminApi();
  const session = useAdminSessionStore();
  const productStore = useAdminProductStore();

  const activeTab = ref<'orders' | 'tempOrders' | 'refunds' | 'callbacks'>('orders');
  const loading = ref(false);
  const error = ref<unknown>(null);

  const filterOrderNo = ref('');
  const filterChannelOutTradeNo = ref('');
  const filterPayMchId = ref('');
  const filterOnlyDuplicate = ref(false);
  const orders = ref<AdminOrder[]>([]);
  const ordersTotal = ref(0);
  const ordersPage = ref(1);

  const detailDrawerVisible = ref(false);
  const detailOrder = ref<AdminOrder | null>(null);

  const tempOrders = ref<AdminTempOrder[]>([]);
  const tempOrdersTotal = ref(0);
  const tempOrdersPage = ref(1);

  const refunds = ref<AdminOrderRefund[]>([]);
  const refundsTotal = ref(0);
  const refundsPage = ref(1);

  const callbacks = ref<AdminOrderCallback[]>([]);
  const callbacksTotal = ref(0);
  const callbacksPage = ref(1);
  const callbackSettingForm = reactive({
    enabled: false,
    notifyUrl: '',
    signSecret: '',
    hasSignSecret: false,
  });
  const savingCallbackSetting = ref(false);

  /** 根据当前页签拉取对应数据。 */
  async function loadCurrentTab() {
    if (!productStore.currentProductKey) return;
    loading.value = true;
    error.value = null;
    try {
      const orderNo = filterOrderNo.value.trim() || undefined;
      if (activeTab.value === 'orders') {
        const res = await api.listOrders({
          page: ordersPage.value,
          pageSize: 20,
          orderNo,
          channelOutTradeNo: filterChannelOutTradeNo.value.trim() || undefined,
          payMchId: filterPayMchId.value.trim() || undefined,
          onlyDuplicate: filterOnlyDuplicate.value ? '1' : undefined,
        });
        orders.value = res.items;
        ordersTotal.value = res.total;
      } else if (activeTab.value === 'tempOrders') {
        const res = await api.listTempOrders({ page: tempOrdersPage.value, pageSize: 20, orderNo });
        tempOrders.value = res.items;
        tempOrdersTotal.value = res.total;
      } else if (activeTab.value === 'refunds') {
        const res = await api.listOrderRefunds({ page: refundsPage.value, pageSize: 20, orderNo });
        refunds.value = res.items;
        refundsTotal.value = res.total;
      } else {
        const [setting, cbRes] = await Promise.all([
          api.getPaymentCallbackSetting(),
          api.listOrderCallbacks({ page: callbacksPage.value, pageSize: 20, orderNo }),
        ]);
        callbackSettingForm.enabled = setting.enabled;
        callbackSettingForm.notifyUrl = setting.notifyUrl;
        callbackSettingForm.signSecret = setting.signSecret;
        callbackSettingForm.hasSignSecret = setting.hasSignSecret;
        callbacks.value = cbRes.items;
        callbacksTotal.value = cbRes.total;
      }
    } catch (err) {
      error.value = err;
    } finally {
      loading.value = false;
    }
  }

  /** 查看单笔正式订单详情（含 order_extras 归因与 params 动态扩展数据）。 */
  async function openOrderDetail(row: AdminOrder) {
    error.value = null;
    try {
      detailOrder.value = await api.getOrder(row.id);
      detailDrawerVisible.value = true;
    } catch (err) {
      error.value = err;
    }
  }

  /** 对已支付正式订单发起整单退款。 */
  async function handleRefund(row: AdminOrder) {
    await runWithPrompt({
      message: `确认对订单 ${row.orderNo} 发起整单退款吗？系统将异步回收会员权益并原路退回优惠券。`,
      title: '订单退款确认',
      inputPlaceholder: '请输入退款原因（可选）',
      action: async (reason) => {
        await api.refundOrder(row.id, { reason: reason || '' });
      },
      successMessage: '退款已受理，正在异步回收权益并退券',
      onSuccess: loadCurrentTab,
      errorRef: error,
    });
  }

  /** 对滞留待履约或履约失败的正式订单手动重推异步履约。 */
  async function handleRetryFulfill(row: AdminOrder) {
    await runWithConfirm({
      message: `确认为订单 ${row.orderNo} 重新投递异步履约事件吗？`,
      title: '重推履约确认',
      action: async () => {
        await api.retryOrderFulfill(row.id);
      },
      successMessage: '已重新投递履约事件',
      onSuccess: loadCurrentTab,
      errorRef: error,
    });
  }

  /** 保存全局统一支付/退款异步回调设置（留空或掩码不覆盖原密钥）。 */
  async function saveCallbackSetting() {
    savingCallbackSetting.value = true;
    error.value = null;
    try {
      const saved = await api.updatePaymentCallbackSetting({
        enabled: callbackSettingForm.enabled,
        notifyUrl: callbackSettingForm.notifyUrl.trim(),
        signSecret: callbackSettingForm.signSecret.trim(),
      });
      callbackSettingForm.enabled = saved.enabled;
      callbackSettingForm.notifyUrl = saved.notifyUrl;
      callbackSettingForm.signSecret = saved.signSecret;
      callbackSettingForm.hasSignSecret = saved.hasSignSecret;
      ElMessage.success('全局支付/退款回调配置已保存');
    } catch (err) {
      error.value = err;
    } finally {
      savingCallbackSetting.value = false;
    }
  }

  /** 手动向第三方网关查询未支付临时单实际支付状态并自动转正入账。 */
  async function handleSyncTempOrderPay(row: AdminTempOrder) {
    try {
      await api.syncTempOrderPay(row.id);
      ElMessage.success('已同步支付状态并转正入账');
      await loadCurrentTab();
    } catch (err) {
      error.value = err;
    }
  }

  /** 手动重推单条外部 HTTP 回调通知任务。 */
  async function handleRetryCallback(row: AdminOrderCallback) {
    try {
      await api.retryOrderCallback(row.id);
      ElMessage.success('已重新入队推送回调');
      await loadCurrentTab();
    } catch (err) {
      error.value = err;
    }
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

  /** 点击来源订单号或衍生重复付款单号快速定位至目标订单。 */
  function jumpToOrderNo(targetOrderNo: string) {
    detailDrawerVisible.value = false;
    activeTab.value = 'orders';
    filterOrderNo.value = targetOrderNo;
    filterChannelOutTradeNo.value = '';
    filterPayMchId.value = '';
    filterOnlyDuplicate.value = false;
    ordersPage.value = 1;
    void loadCurrentTab();
  }

  return {
    session,
    productStore,
    activeTab,
    loading,
    error,
    filterOrderNo,
    filterChannelOutTradeNo,
    filterPayMchId,
    filterOnlyDuplicate,
    orders,
    ordersTotal,
    ordersPage,
    detailDrawerVisible,
    detailOrder,
    tempOrders,
    tempOrdersTotal,
    tempOrdersPage,
    refunds,
    refundsTotal,
    refundsPage,
    callbacks,
    callbacksTotal,
    callbacksPage,
    callbackSettingForm,
    savingCallbackSetting,
    loadCurrentTab,
    openOrderDetail,
    jumpToOrderNo,
    handleRefund,
    handleRetryFulfill,
    handleSyncTempOrderPay,
    saveCallbackSetting,
    handleRetryCallback,
  };
}
