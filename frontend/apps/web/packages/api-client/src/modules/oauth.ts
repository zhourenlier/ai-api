/**
 * 模块说明：Web 客户端 SDK 第三方多平台登录与绑定模块，覆盖 PC 扫码、微信公众号 H5、微信小程序登录及个人中心绑定解绑。
 */
import type { InternalRequestOptions } from '../core/transport';
import type { SessionManager } from '../session/session-manager';
import type {
  OAuthAuthorizeData,
  OAuthAuthorizeInput,
  OAuthCallbackInput,
  OAuthMiniAppLoginInput,
  OAuthUnbindInput,
  RequestOptions,
  UserLoginData,
  UserOAuthBindingItem,
  UserOAuthBindingListData,
} from '../types';

export interface OAuthModule {
  /** 发起未登录态第三方网页授权（支持 PC 网站扫码 web 与微信公众号 H5 网页授权 mp）。 */
  authorizeLogin(input: OAuthAuthorizeInput, options?: RequestOptions): Promise<OAuthAuthorizeData>;
  /** 提交网页扫码或公众号 H5 回调 code 与 state，完成登录并自动持久化双 Token 会话。 */
  loginByCallback(input: OAuthCallbackInput, options?: RequestOptions): Promise<UserLoginData>;
  /** 使用微信小程序 wx.login() 返回的 code 登录并自动持久化双 Token 会话。 */
  loginByMiniApp(input: OAuthMiniAppLoginInput, options?: RequestOptions): Promise<UserLoginData>;
  /** 查询当前登录用户已绑定的第三方平台列表与覆盖终端形态。 */
  listMyBindings(options?: RequestOptions): Promise<UserOAuthBindingItem[]>;
  /** 已登录用户发起 PC 扫码或微信公众号 H5 第三方账号绑定。 */
  authorizeBind(input: OAuthAuthorizeInput, options?: RequestOptions): Promise<OAuthAuthorizeData>;
  /** 已登录用户提交回调 code 与 state 完成第三方账号绑定。 */
  bindByCallback(
    input: OAuthCallbackInput,
    options?: RequestOptions,
  ): Promise<UserOAuthBindingItem[]>;
  /** 已登录用户在微信小程序内传 code 绑定微信账号。 */
  bindByMiniApp(
    input: OAuthMiniAppLoginInput,
    options?: RequestOptions,
  ): Promise<UserOAuthBindingItem[]>;
  /** 已登录用户解绑指定第三方平台账号（含后端防死号校验）。 */
  unbind(input: OAuthUnbindInput, options?: RequestOptions): Promise<UserOAuthBindingItem[]>;
}

/** 创建第三方多平台登录与个人中心绑定解绑子模块。 */
export function createOAuthModule(
  request: <T>(path: string, options?: InternalRequestOptions) => Promise<T>,
  session: SessionManager,
  getProductKey: () => string,
): OAuthModule {
  /** 将第三方登录成功返回的双 Token 凭证写入当前产品会话存储。 */
  async function persistLoginSession(data: UserLoginData, options: RequestOptions) {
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
  }

  return {
    authorizeLogin: (input, options = {}) =>
      request<OAuthAuthorizeData>('/api/v1/auth/oauth/authorize', {
        ...options,
        method: 'POST',
        body: input,
        productScoped: true,
        skipAutoRefresh: true,
      }),
    loginByCallback: async (input, options = {}) => {
      const data = await request<UserLoginData>('/api/v1/auth/oauth/callback', {
        ...options,
        method: 'POST',
        body: input,
        productScoped: true,
        skipAutoRefresh: true,
      });
      await persistLoginSession(data, options);
      return data;
    },
    loginByMiniApp: async (input, options = {}) => {
      const data = await request<UserLoginData>('/api/v1/auth/oauth/miniapp/login', {
        ...options,
        method: 'POST',
        body: input,
        productScoped: true,
        skipAutoRefresh: true,
      });
      await persistLoginSession(data, options);
      return data;
    },
    listMyBindings: async (options = {}) => {
      const data = await request<UserOAuthBindingListData>('/api/v1/users/me/oauth-bindings', {
        ...options,
        method: 'GET',
        productScoped: true,
      });
      return data.items;
    },
    authorizeBind: (input, options = {}) =>
      request<OAuthAuthorizeData>('/api/v1/users/me/oauth-bindings/authorize', {
        ...options,
        method: 'POST',
        body: input,
        productScoped: true,
      }),
    bindByCallback: async (input, options = {}) => {
      const data = await request<UserOAuthBindingListData>(
        '/api/v1/users/me/oauth-bindings/callback',
        {
          ...options,
          method: 'POST',
          body: input,
          productScoped: true,
        },
      );
      return data.items;
    },
    bindByMiniApp: async (input, options = {}) => {
      const data = await request<UserOAuthBindingListData>(
        '/api/v1/users/me/oauth-bindings/miniapp',
        {
          ...options,
          method: 'POST',
          body: input,
          productScoped: true,
        },
      );
      return data.items;
    },
    unbind: async (input, options = {}) => {
      const data = await request<UserOAuthBindingListData>(
        '/api/v1/users/me/oauth-bindings/unbind',
        {
          ...options,
          method: 'POST',
          body: input,
          productScoped: true,
        },
      );
      return data.items;
    },
  };
}
