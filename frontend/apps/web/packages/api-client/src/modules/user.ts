/**
 * 模块说明：Web 客户端 SDK 用户自助业务模块（个人资料、修改资料、修改密码与自助注销）。
 */
import type { InternalRequestOptions } from '../core/transport';
import type { SessionManager } from '../session/session-manager';
import type {
  PublicUser,
  RequestOptions,
  UserCancelSelfInput,
  UserChangePasswordInput,
  UserEmailBindInput,
  UserUpdateProfileInput,
} from '../types';

export interface UserModule {
  me(options?: RequestOptions): Promise<PublicUser>;
  get(id: number, options?: RequestOptions): Promise<PublicUser>;
  updateProfile(input: UserUpdateProfileInput, options?: RequestOptions): Promise<PublicUser>;
  bindEmail(input: UserEmailBindInput, options?: RequestOptions): Promise<PublicUser>;
  changePassword(input: UserChangePasswordInput, options?: RequestOptions): Promise<void>;
  cancel(input: UserCancelSelfInput, options?: RequestOptions): Promise<void>;
}

/** 创建用户自助模块，自助注销成功后自动清理本地双 Token 会话。 */
export function createUserModule(
  request: <T>(path: string, opts?: InternalRequestOptions) => Promise<T>,
  session: SessionManager,
  getProductKey: () => string,
): UserModule {
  return Object.freeze<UserModule>({
    me: (options = {}) =>
      request<PublicUser>('/api/v1/users/me', {
        ...options,
        method: 'GET',
        productScoped: true,
      }),
    get: (id, options = {}) =>
      request<PublicUser>(`/api/v1/users/${id}`, {
        ...options,
        method: 'GET',
        productScoped: true,
      }),
    updateProfile: (input, options = {}) =>
      request<PublicUser>('/api/v1/users/me', {
        ...options,
        method: 'PATCH',
        body: input,
        productScoped: true,
      }),
    bindEmail: (input, options = {}) =>
      request<PublicUser>('/api/v1/users/me/email/bind', {
        ...options,
        method: 'POST',
        body: input,
        productScoped: true,
      }),
    changePassword: async (input, options = {}) => {
      await request<Record<string, unknown>>('/api/v1/users/me/password', {
        ...options,
        method: 'POST',
        body: input,
        productScoped: true,
      });
    },
    cancel: async (input, options = {}) => {
      await request<Record<string, unknown>>('/api/v1/users/me/cancel', {
        ...options,
        method: 'POST',
        body: input,
        productScoped: true,
      });
      await session.clear(options.productKey?.trim() || getProductKey());
    },
  });
}
