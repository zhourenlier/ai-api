/**
 * 模块说明：Web 联调沙盒共享业务逻辑，完全经可移植 @project/api-client SDK 调用，不直接操作本地 Token 或设备码存储。
 */
import { onMounted, onScopeDispose, reactive, ref } from 'vue';
import {
  ApiError,
  SOURCE_EVENT_OPTIONS,
  type PublicUser,
  type SmsScene,
  type SourceEventReportData,
  type SourceEventType,
  type UserAuthConfig,
  type WebSdk,
} from '@project/api-client';
import { lastResponseRequestId, webSdk } from '../../../app/api';
import { onProductKeyChanged, useWebProductStore } from '../../../shared/product/product-context';

export { SOURCE_EVENT_OPTIONS };

/** 格式化联调异常信息，保留后端 error code 与 requestId 便于排查。 */
function formatSandboxError(cause: unknown): string {
  if (cause instanceof ApiError) {
    const req = cause.requestId ? ` [requestId=${cause.requestId}]` : '';
    return `${cause.code} (HTTP ${cause.httpStatus}): ${cause.message}${req}`;
  }
  return cause instanceof Error ? cause.message : '请求失败，请检查后端服务状态。';
}

/** 创建当前子产品联调沙盒状态与交互方法，供 PC 与 Mobile 首页共享。 */
export function useDevSandbox(sdk: WebSdk = webSdk) {
  const productStore = useWebProductStore();

  const deviceCode = ref<string>('');
  const accessToken = ref<string>('');
  const currentUser = ref<PublicUser | null>(null);
  const authConfig = ref<UserAuthConfig>({
    passwordRegisterEnabled: true,
    passwordLoginEnabled: true,
    webOAuthProviders: [],
    mpOAuthProviders: [],
    miniAppOAuthProviders: [],
    cdnBaseUrl: '',
  });
  const authLoading = ref(false);
  const authFeedback = ref('');
  const authError = ref('');

  const authForm = reactive({
    username: '',
    password: '',
    nickname: '',
  });

  const phoneForm = reactive<{
    phone: string;
    scene: SmsScene;
    code: string;
  }>({
    phone: '',
    scene: 'login',
    code: '',
  });
  const captchaModalOpen = ref(false);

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

  /** 同步 SDK 中的设备码与当前产品会话状态。 */
  async function syncSdkState(): Promise<void> {
    deviceCode.value = await sdk.device.getDeviceCode();
    const sess = await sdk.session.hydrate(productStore.productKey);
    accessToken.value = sess?.accessToken ?? '';
  }

  /** 拉取当前子产品的注册与登录开关配置。 */
  async function loadAuthConfig(): Promise<void> {
    try {
      authConfig.value = await sdk.auth.getConfig();
    } catch {
      // 沙盒初始化阶段忽略非关键错误
    }
  }

  const stopSessionSub = sdk.session.onChange((session, key) => {
    if (key === productStore.productKey) {
      accessToken.value = session?.accessToken ?? '';
      if (!session) currentUser.value = null;
    }
  });

  const stopWatchProduct = onProductKeyChanged(() => {
    currentUser.value = null;
    authFeedback.value = '';
    authError.value = '';
    eventResult.value = null;
    eventError.value = '';
    void syncSdkState();
    void loadAuthConfig();
  });

  onMounted(() => {
    void syncSdkState();
    void loadAuthConfig();
  });

  onScopeDispose(() => {
    stopSessionSub();
    stopWatchProduct();
  });

  /** 重新生成新的 X-Device-Code，便于本地测试新设备 UV 与多设备上限挤下线。 */
  async function refreshDeviceCode(): Promise<void> {
    deviceCode.value = await sdk.device.regenerateDeviceCode();
  }

  /** 在当前子产品下以账号密码注册新用户。 */
  async function submitRegister(): Promise<void> {
    if (!authForm.username.trim() || !authForm.password) {
      authError.value = '请输入用户名与密码。';
      return;
    }
    authLoading.value = true;
    authError.value = '';
    authFeedback.value = '';
    try {
      const user = await sdk.auth.register({
        username: authForm.username.trim(),
        password: authForm.password,
        nickname: authForm.nickname.trim() || undefined,
      });
      currentUser.value = user;
      authFeedback.value = `已在 [${productStore.productKey}] 注册用户 #${user.id}（requestId=${lastResponseRequestId.value ?? '-'}）`;
    } catch (cause) {
      authError.value = formatSandboxError(cause);
    } finally {
      authLoading.value = false;
    }
  }

  /** 在当前子产品下登录，双 Token 由 SDK 自动按产品隔离持久化。 */
  async function submitLogin(): Promise<void> {
    if (!authForm.username.trim() || !authForm.password) {
      authError.value = '请输入用户名与密码。';
      return;
    }
    authLoading.value = true;
    authError.value = '';
    authFeedback.value = '';
    try {
      const data = await sdk.auth.login({
        username: authForm.username.trim(),
        password: authForm.password,
      });
      currentUser.value = data.user;
      authFeedback.value = `已在 [${productStore.productKey}] 登录成功（requestId=${lastResponseRequestId.value ?? '-'}）`;
    } catch (cause) {
      authError.value = formatSandboxError(cause);
    } finally {
      authLoading.value = false;
    }
  }

  /** 主动调用双 Token 刷新接口轮换 Access 与 Refresh Token。 */
  async function refreshSession(): Promise<void> {
    authLoading.value = true;
    authError.value = '';
    authFeedback.value = '';
    try {
      await sdk.auth.refresh();
      authFeedback.value = `已在 [${productStore.productKey}] 完成主动 Token 刷新（旧 Token 宽限 10 分钟）`;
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
      currentUser.value = await sdk.user.me();
      authFeedback.value = `已拉取 [${productStore.productKey}] 当前用户资料（requestId=${lastResponseRequestId.value ?? '-'}）`;
    } catch (cause) {
      authError.value = formatSandboxError(cause);
    } finally {
      authLoading.value = false;
    }
  }

  /** 退出当前子产品登录：由 SDK 通知服务端吊销会话并清理本地双 Token。 */
  async function logout(): Promise<void> {
    await sdk.auth.logout();
    currentUser.value = null;
    authFeedback.value = `已退出 [${productStore.productKey}] 登录并清除本地令牌。`;
    authError.value = '';
  }

  /** 触发发短信前的滑动拼图验证弹窗；校验手机号非空后打开拼图。 */
  function openSmsCaptcha(): void {
    if (!phoneForm.phone.trim()) {
      authError.value = '请输入手机号。';
      return;
    }
    authError.value = '';
    captchaModalOpen.value = true;
  }

  /** 发送统一幂等短信验证码（login / bind），携带滑动拼图核验签发的一次性 captchaTicket。 */
  async function submitSendSmsCode(captchaTicket: string): Promise<void> {
    captchaModalOpen.value = false;
    if (!phoneForm.phone.trim()) {
      authError.value = '请输入手机号。';
      return;
    }
    authLoading.value = true;
    authError.value = '';
    authFeedback.value = '';
    try {
      const res = await sdk.auth.sendSmsCode({
        phone: phoneForm.phone.trim(),
        scene: phoneForm.scene,
        captchaTicket,
      });
      authFeedback.value = `短信已入 sms 队列（scene=${res.scene}，messageId=${res.messageId}，冷却 ${res.cooldownSeconds}s，请从 Worker 日志获取验证码）`;
    } catch (cause) {
      authError.value = formatSandboxError(cause);
    } finally {
      authLoading.value = false;
    }
  }

  /** 使用手机号与短信验证码登录（未注册手机号将自动创建账号并持久化双 Token）。 */
  async function submitPhoneLogin(): Promise<void> {
    if (!phoneForm.phone.trim() || !phoneForm.code.trim()) {
      authError.value = '请输入手机号与短信验证码。';
      return;
    }
    authLoading.value = true;
    authError.value = '';
    authFeedback.value = '';
    try {
      const data = await sdk.auth.loginByPhone({
        phone: phoneForm.phone.trim(),
        code: phoneForm.code.trim(),
      });
      currentUser.value = data.user;
      authFeedback.value = `已在 [${productStore.productKey}] 通过手机号登录成功（requestId=${lastResponseRequestId.value ?? '-'}）`;
    } catch (cause) {
      authError.value = formatSandboxError(cause);
    } finally {
      authLoading.value = false;
    }
  }

  /** 向当前子产品上报一条推广渠道闭环事件（POST /api/v1/events/report）。 */
  async function submitEvent(): Promise<void> {
    eventLoading.value = true;
    eventError.value = '';
    eventResult.value = null;
    try {
      const data = await sdk.event.report({
        source: eventForm.source.trim() || 'default',
        eventType: eventForm.eventType,
      });
      eventResult.value = { data, requestId: lastResponseRequestId.value ?? '' };
    } catch (cause) {
      eventError.value = formatSandboxError(cause);
    } finally {
      eventLoading.value = false;
    }
  }

  return {
    productStore,
    deviceCode,
    accessToken,
    currentUser,
    authConfig,
    authLoading,
    authFeedback,
    authError,
    authForm,
    phoneForm,
    captchaModalOpen,
    eventForm,
    eventLoading,
    eventResult,
    eventError,
    loadAuthConfig,
    refreshDeviceCode,
    submitRegister,
    submitLogin,
    openSmsCaptcha,
    submitSendSmsCode,
    submitPhoneLogin,
    refreshSession,
    loadCurrentUser,
    logout,
    submitEvent,
  };
}
