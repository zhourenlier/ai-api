/**
 * 模块说明：Web 联调沙盒共享业务逻辑（设备码重置、子产品用户注册/登录/鉴权与推广事件上报）。
 */
import { onScopeDispose, reactive, ref } from 'vue';
import {
  ApiError,
  type PublicApiClient,
  type PublicUser,
  type SourceEventReportData,
  type SourceEventType,
} from '@project/api-client';
import { getOrCreateDeviceCode, publicApi, regenerateDeviceCode } from '../../../app/api';
import { onProductKeyChanged, useWebProductStore } from '../../../shared/product/product-context';

/** 推广渠道闭环事件整数枚举选项（与后端 server/model/source_event.go 保持一致）。 */
export const SOURCE_EVENT_OPTIONS: ReadonlyArray<{ label: string; value: SourceEventType }> = [
  { label: '1 - 访问 (visit)', value: 1 },
  { label: '2 - 下载 (download)', value: 2 },
  { label: '3 - 启动安装 (preinstall)', value: 3 },
  { label: '4 - 安装成功 (install)', value: 4 },
  { label: '5 - 安装失败 (install_fail)', value: 5 },
  { label: '6 - 上线活跃 (online)', value: 6 },
  { label: '7 - 用户登录 (login)', value: 7 },
  { label: '8 - 创建订单 (order)', value: 8 },
  { label: '9 - 购买支付 (buy)', value: 9 },
  { label: '10 - 卸载 (uninstall)', value: 10 },
];

/** 格式化联调异常信息，保留后端 error code 与 requestId 便于排查。 */
function formatSandboxError(cause: unknown): string {
  if (cause instanceof ApiError) {
    const req = cause.requestId ? ` [requestId=${cause.requestId}]` : '';
    return `${cause.code} (HTTP ${cause.httpStatus}): ${cause.message}${req}`;
  }
  return cause instanceof Error ? cause.message : '请求失败，请检查后端服务状态。';
}

/** 创建当前子产品联调沙盒状态与交互方法，供 PC 与 Mobile 首页共享。 */
export function useDevSandbox(client: PublicApiClient = publicApi) {
  const productStore = useWebProductStore();

  const deviceCode = ref<string>(getOrCreateDeviceCode());
  const currentUser = ref<PublicUser | null>(null);
  const authLoading = ref(false);
  const authFeedback = ref('');
  const authError = ref('');

  const authForm = reactive({
    username: '',
    password: '',
    nickname: '',
  });

  const eventForm = reactive<{
    source: string;
    eventType: SourceEventType;
  }>({
    source: 'default',
    eventType: 6,
  });

  const eventLoading = ref(false);
  const eventResult = ref<{ data: SourceEventReportData; requestId: string } | null>(null);
  const eventError = ref('');

  const stopWatchProduct = onProductKeyChanged(() => {
    currentUser.value = null;
    authFeedback.value = '';
    authError.value = '';
    eventResult.value = null;
    eventError.value = '';
  });

  onScopeDispose(stopWatchProduct);

  /** 重新生成新的 X-Device-Code，便于本地测试新设备 UV 计数。 */
  function refreshDeviceCode(): void {
    deviceCode.value = regenerateDeviceCode();
  }

  /** 在当前子产品下注册新用户。 */
  async function submitRegister(): Promise<void> {
    if (!authForm.username.trim() || !authForm.password) {
      authError.value = '请输入用户名与密码。';
      return;
    }
    authLoading.value = true;
    authError.value = '';
    authFeedback.value = '';
    try {
      const resp = await client.registerUser({
        username: authForm.username.trim(),
        password: authForm.password,
        nickname: authForm.nickname.trim() || authForm.username.trim(),
      });
      currentUser.value = resp.data;
      authFeedback.value = `已在 [${productStore.productKey}] 注册用户 #${resp.data.id}（requestId=${resp.requestId}）`;
    } catch (cause) {
      authError.value = formatSandboxError(cause);
    } finally {
      authLoading.value = false;
    }
  }

  /** 在当前子产品下登录并按产品独立持久化客户端 JWT Token。 */
  async function submitLogin(): Promise<void> {
    if (!authForm.username.trim() || !authForm.password) {
      authError.value = '请输入用户名与密码。';
      return;
    }
    authLoading.value = true;
    authError.value = '';
    authFeedback.value = '';
    try {
      const resp = await client.loginUser({
        username: authForm.username.trim(),
        password: authForm.password,
      });
      productStore.setToken(resp.data.token);
      currentUser.value = resp.data.user;
      authFeedback.value = `已在 [${productStore.productKey}] 登录成功（requestId=${resp.requestId}）`;
    } catch (cause) {
      authError.value = formatSandboxError(cause);
    } finally {
      authLoading.value = false;
    }
  }

  /** 校验当前子产品已保存 Token 对应的 /api/v1/users/me 资料。 */
  async function loadCurrentUser(): Promise<void> {
    authLoading.value = true;
    authError.value = '';
    authFeedback.value = '';
    try {
      const resp = await client.getCurrentUser();
      currentUser.value = resp.data;
      authFeedback.value = `已拉取 [${productStore.productKey}] 当前用户资料（requestId=${resp.requestId}）`;
    } catch (cause) {
      authError.value = formatSandboxError(cause);
    } finally {
      authLoading.value = false;
    }
  }

  /** 清除当前子产品的登录 Token（不影响其他子产品的本地登录态）。 */
  function logout(): void {
    productStore.clearToken();
    currentUser.value = null;
    authFeedback.value = `已清除 [${productStore.productKey}] 的本地登录令牌。`;
    authError.value = '';
  }

  /** 向当前子产品上报一条推广渠道闭环事件（POST /api/v1/events/report）。 */
  async function submitEvent(): Promise<void> {
    eventLoading.value = true;
    eventError.value = '';
    eventResult.value = null;
    try {
      const resp = await client.reportEvent({
        source: eventForm.source.trim() || 'default',
        eventType: eventForm.eventType,
      });
      eventResult.value = { data: resp.data, requestId: resp.requestId };
    } catch (cause) {
      eventError.value = formatSandboxError(cause);
    } finally {
      eventLoading.value = false;
    }
  }

  return {
    productStore,
    deviceCode,
    currentUser,
    authLoading,
    authFeedback,
    authError,
    authForm,
    eventForm,
    eventLoading,
    eventResult,
    eventError,
    refreshDeviceCode,
    submitRegister,
    submitLogin,
    loadCurrentUser,
    logout,
    submitEvent,
  };
}
