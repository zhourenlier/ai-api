import { computed, ref } from 'vue';
import { defineStore } from 'pinia';
import {
  ApiError,
  isApiError,
  type AdminClient,
  type LoginInput,
  type LoginTotpInput,
  type Principal,
} from '@project/api-client';
import { hasRequiredPermissions } from '../../navigation/admin-navigation';

export type AdminSessionStatus = 'authenticated' | 'guest' | 'recovery-error' | 'unknown';

function loadStoredToken() {
  if (typeof window === 'undefined') return '';
  try {
    return window.localStorage.getItem('admin_access_token') ?? '';
  } catch {
    return '';
  }
}

function persistToken(token: string) {
  if (typeof window === 'undefined') return;
  try {
    if (token) window.localStorage.setItem('admin_access_token', token);
    else window.localStorage.removeItem('admin_access_token');
  } catch {
    // 浏览器隐私策略禁止存储时仍维持当前会话，不向页面伪造业务错误。
  }
}

/**
 * 管理 Admin 本地登录状态；仅 401 会清理 Token，恢复链路的网络或服务错误保留会话供用户重试。
 */
export const useAdminSessionStore = defineStore('admin-session', () => {
  const accessToken = ref(loadStoredToken());
  const principal = ref<Principal | null>(null);
  const status = ref<AdminSessionStatus>(accessToken.value ? 'unknown' : 'guest');
  const recoveryError = ref<ApiError | null>(null);
  let client: AdminClient | null = null;
  let recoveryTask: Promise<void> | null = null;
  let sessionEpoch = 0;

  const isAuthenticated = computed(() => status.value === 'authenticated');
  const permissions = computed(() => principal.value?.permissions ?? []);

  function configureClient(value: AdminClient) {
    client = value;
  }

  function requireClient() {
    if (!client) throw new Error('Admin Session 尚未配置 API Client。');
    return client;
  }

  function establish(token: string, admin: Principal) {
    sessionEpoch += 1;
    accessToken.value = token;
    principal.value = admin;
    recoveryError.value = null;
    status.value = 'authenticated';
    persistToken(token);
  }

  function markUnauthorized() {
    sessionEpoch += 1;
    accessToken.value = '';
    principal.value = null;
    recoveryError.value = null;
    status.value = 'guest';
    persistToken('');
  }

  function hasPermissions(requiredPermissions: readonly string[]) {
    return hasRequiredPermissions(permissions.value, requiredPermissions);
  }

  async function restore() {
    if (status.value === 'authenticated' || !accessToken.value) {
      if (!accessToken.value) status.value = 'guest';
      return;
    }
    if (recoveryTask) return recoveryTask;

    status.value = 'unknown';
    recoveryError.value = null;
    const restoringToken = accessToken.value;
    const restoringEpoch = sessionEpoch;
    recoveryTask = requireClient()
      .me()
      .then((admin) => {
        if (sessionEpoch !== restoringEpoch || accessToken.value !== restoringToken) return;
        establish(restoringToken, admin);
      })
      .catch((error: unknown) => {
        if (sessionEpoch !== restoringEpoch || accessToken.value !== restoringToken) return;
        if (isApiError(error) && error.httpStatus === 401) {
          markUnauthorized();
          return;
        }
        recoveryError.value = isApiError(error)
          ? error
          : new ApiError({
              message: '无法恢复登录状态',
              httpStatus: 0,
              code: 'SESSION_RECOVERY_FAILED',
              requestId: '',
            });
        status.value = 'recovery-error';
      })
      .finally(() => {
        recoveryTask = null;
      });
    return recoveryTask;
  }

  async function retryRecovery() {
    if (!accessToken.value) {
      status.value = 'guest';
      return;
    }
    status.value = 'unknown';
    await restore();
  }

  async function login(
    input: LoginInput,
  ): Promise<{ requiresTotp: boolean; challengeToken?: string }> {
    const result = await requireClient().login(input);
    if (result.requiresTotp) {
      return { requiresTotp: true, challengeToken: result.challengeToken };
    }
    if (!result.accessToken || !result.admin) {
      throw new Error('登录响应缺少会话令牌或管理员信息。');
    }
    establish(result.accessToken, result.admin);
    return { requiresTotp: false };
  }

  async function loginTotp(input: LoginTotpInput) {
    const result = await requireClient().loginTotp(input);
    if (!result.accessToken || !result.admin) {
      throw new Error('二次验证响应缺少会话令牌或管理员信息。');
    }
    establish(result.accessToken, result.admin);
  }

  async function refreshPrincipal() {
    if (!accessToken.value) return;
    const admin = await requireClient().me();
    principal.value = admin;
  }

  async function logout() {
    try {
      if (accessToken.value) await requireClient().logout();
    } finally {
      markUnauthorized();
    }
  }

  return {
    accessToken,
    establish,
    hasPermissions,
    isAuthenticated,
    login,
    loginTotp,
    logout,
    markUnauthorized,
    permissions,
    principal,
    recoveryError,
    refreshPrincipal,
    restore,
    retryRecovery,
    status,
    configureClient,
  };
});

export type AdminSessionStore = ReturnType<typeof useAdminSessionStore>;
