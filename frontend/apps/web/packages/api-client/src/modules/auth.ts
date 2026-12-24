/**
 * 模块说明：Web 客户端 SDK 认证业务模块（认证开关、注册、双 Token 登录、主动刷新、退出登录）。
 */
import type { InternalRequestOptions } from '../core/transport';
import type { SessionManager } from '../session/session-manager';
import type {
  EmailSendData,
  EmailSendInput,
  PublicUser,
  RequestOptions,
  SmsSendData,
  SmsSendInput,
  UserAuthConfig,
  UserEmailLoginInput,
  UserLoginData,
  UserLoginInput,
  UserPhoneLoginInput,
  UserRegisterInput,
  UserTokenPair,
} from '../types';

export interface AuthModule {
  getConfig(options?: RequestOptions): Promise<UserAuthConfig>;
  register(input: UserRegisterInput, options?: RequestOptions): Promise<PublicUser>;
  login(input: UserLoginInput, options?: RequestOptions): Promise<UserLoginData>;
  sendSmsCode(input: SmsSendInput, options?: RequestOptions): Promise<SmsSendData>;
  loginByPhone(input: UserPhoneLoginInput, options?: RequestOptions): Promise<UserLoginData>;
  sendEmailCode(input: EmailSendInput, options?: RequestOptions): Promise<EmailSendData>;
  loginByEmail(input: UserEmailLoginInput, options?: RequestOptions): Promise<UserLoginData>;
  refresh(options?: RequestOptions): Promise<UserTokenPair>;
  logout(options?: RequestOptions): Promise<void>;
}

/** 创建认证模块：登录与刷新成功后自动落盘双 Token，退出登录时同步清理本地会话。 */
export function createAuthModule(
  request: <T>(path: string, opts?: InternalRequestOptions) => Promise<T>,
  performRefresh: (productKey: string) => Promise<UserTokenPair | null>,
  session: SessionManager,
  getProductKey: () => string,
): AuthModule {
  return Object.freeze<AuthModule>({
    getConfig: (options = {}) =>
      request<UserAuthConfig>('/api/v1/auth/config', {
        ...options,
        method: 'GET',
        productScoped: true,
        skipAutoRefresh: true,
      }),
    register: (input, options = {}) =>
      request<PublicUser>('/api/v1/users', {
        ...options,
        method: 'POST',
        body: input,
        productScoped: true,
        skipAutoRefresh: true,
      }),
    login: async (input, options = {}) => {
      const data = await request<UserLoginData>('/api/v1/users/login', {
        ...options,
        method: 'POST',
        body: input,
        productScoped: true,
        skipAutoRefresh: true,
      });
      const productKey = options.productKey?.trim() || getProductKey();
      await session.setSession(
        {
          accessToken: data.accessToken || data.token,
          accessExpiresAt: data.accessExpiresAt,
          refreshToken: data.refreshToken,
          refreshExpiresAt: data.refreshExpiresAt,
        },
        productKey,
      );
      return data;
    },
    sendSmsCode: (input, options = {}) =>
      request<SmsSendData>('/api/v1/sms/send', {
        ...options,
        method: 'POST',
        body: input,
        productScoped: true,
        skipAutoRefresh: input.scene === 'login',
      }),
    loginByPhone: async (input, options = {}) => {
      const data = await request<UserLoginData>('/api/v1/users/login/phone', {
        ...options,
        method: 'POST',
        body: input,
        productScoped: true,
        skipAutoRefresh: true,
      });
      const productKey = options.productKey?.trim() || getProductKey();
      await session.setSession(
        {
          accessToken: data.accessToken || data.token,
          accessExpiresAt: data.accessExpiresAt,
          refreshToken: data.refreshToken,
          refreshExpiresAt: data.refreshExpiresAt,
        },
        productKey,
      );
      return data;
    },
    sendEmailCode: (input, options = {}) =>
      request<EmailSendData>('/api/v1/email/send', {
        ...options,
        method: 'POST',
        body: input,
        productScoped: true,
        skipAutoRefresh: input.scene === 'login',
      }),
    loginByEmail: async (input, options = {}) => {
      const data = await request<UserLoginData>('/api/v1/users/login/email', {
        ...options,
        method: 'POST',
        body: input,
        productScoped: true,
        skipAutoRefresh: true,
      });
      const productKey = options.productKey?.trim() || getProductKey();
      await session.setSession(
        {
          accessToken: data.accessToken || data.token,
          accessExpiresAt: data.accessExpiresAt,
          refreshToken: data.refreshToken,
          refreshExpiresAt: data.refreshExpiresAt,
        },
        productKey,
      );
      return data;
    },
    refresh: async (options = {}) => {
      const productKey = options.productKey?.trim() || getProductKey();
      const refreshed = await performRefresh(productKey);
      if (!refreshed) {
        throw new Error('No refresh token available for current product.');
      }
      return refreshed;
    },
    logout: async (options = {}) => {
      const productKey = options.productKey?.trim() || getProductKey();
      const current = await session.getSession(productKey);
      if (current?.accessToken) {
        try {
          await request<Record<string, unknown>>('/api/v1/users/logout', {
            ...options,
            method: 'POST',
            productScoped: true,
          });
        } catch {
          // 即使服务端会话已失效，仍确保清理本地状态
        }
      }
      await session.clear(productKey);
    },
  });
}
