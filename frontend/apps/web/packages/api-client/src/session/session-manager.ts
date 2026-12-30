/**
 * 模块说明：Web 客户端 SDK 会话生命周期管理器，负责双 Token 内存镜像、按产品隔离持久化、跨标签页同步与变更订阅。
 */
import type { SessionInvalidReason } from '../core/error-codes';
import type { PlatformAdapter } from '../platform/types';
import { TokenStore, type StoredSession } from './token-store';

export type SessionChangeListener = (session: StoredSession | null, productKey: string) => void;
export type SessionInvalidListener = (
  reason: SessionInvalidReason,
  productKey: string,
  error: unknown,
) => void;

export interface SessionManagerOptions {
  platform: PlatformAdapter;
  getProductKey: () => string;
  storagePrefix?: string;
  onSessionInvalid?: SessionInvalidListener;
}

const PROACTIVE_REFRESH_WINDOW_MS = 5 * 60 * 1000;

/** 统一管理客户端多产品双 Token 会话状态，屏蔽底层存储与跨标签页同步细节。 */
export class SessionManager {
  private readonly store: TokenStore;
  private readonly getProductKey: () => string;
  private readonly cache = new Map<string, StoredSession | null>();
  private readonly versions = new Map<string, number>();
  private readonly listeners = new Set<SessionChangeListener>();
  private readonly onInvalid?: SessionInvalidListener;
  private readonly unsubscribeStorage?: () => void;

  constructor(options: SessionManagerOptions) {
    this.store = new TokenStore(options.platform.storage, options.storagePrefix);
    this.getProductKey = options.getProductKey;
    this.onInvalid = options.onSessionInvalid;
    if (options.platform.storage.subscribe) {
      this.unsubscribeStorage = options.platform.storage.subscribe((changedKey) => {
        const currentKey = this.getProductKey();
        if (!changedKey || changedKey === this.store.keyOf(currentKey)) {
          void this.hydrate(currentKey);
        }
      });
    }
  }

  /** 从底层存储加载指定产品会话并更新内存镜像（若加载期间发生新写入则放弃旧结果，防止覆盖登录态）。 */
  async hydrate(productKey = this.getProductKey()): Promise<StoredSession | null> {
    const key = productKey.trim();
    if (!key) return null;
    const beforeVer = this.versions.get(key) ?? 0;
    const loaded = await this.store.load(key);
    if ((this.versions.get(key) ?? 0) !== beforeVer) {
      return this.cache.get(key) ?? null;
    }
    this.cache.set(key, loaded);
    this.emitChange(loaded, key);
    return loaded;
  }

  /** 获取当前产品（或指定产品）内存中的会话快照；如尚未加载则从底层存储异步读取。 */
  async getSession(productKey = this.getProductKey()): Promise<StoredSession | null> {
    const key = productKey.trim();
    if (!key) return null;
    if (this.cache.has(key)) {
      return this.cache.get(key) ?? null;
    }
    const loaded = await this.store.load(key);
    this.cache.set(key, loaded);
    return loaded;
  }

  /** 同步读取当前产品内存中的会话快照（未水合时返回 null）。 */
  getCachedSession(productKey = this.getProductKey()): StoredSession | null {
    return this.cache.get(productKey.trim()) ?? null;
  }

  /** 判断当前产品是否已登录（同步读取内存快照）。 */
  isLoggedIn(productKey = this.getProductKey()): boolean {
    return Boolean(this.getCachedSession(productKey)?.accessToken);
  }

  /** 保存新会话（登录或主动刷新成功后自动调用）。 */
  async setSession(
    session: StoredSession | null,
    productKey = this.getProductKey(),
  ): Promise<void> {
    const key = productKey.trim();
    if (!key) return;
    this.versions.set(key, (this.versions.get(key) ?? 0) + 1);
    this.cache.set(key, session);
    await this.store.save(key, session);
    this.emitChange(session, key);
  }

  /** 将登录接口返回的双 Token 响应统一落盘到当前产品（或指定产品）会话存储。 */
  async saveLoginSession(
    data: {
      accessToken?: string;
      token?: string;
      accessExpiresAt?: string;
      refreshToken?: string;
      refreshExpiresAt?: string;
    },
    productKey?: string,
  ): Promise<void> {
    const resolvedKey = productKey?.trim() || this.getProductKey();
    await this.setSession(
      {
        accessToken: data.accessToken || data.token || '',
        accessExpiresAt: data.accessExpiresAt,
        refreshToken: data.refreshToken,
        refreshExpiresAt: data.refreshExpiresAt,
      },
      resolvedKey,
    );
  }

  /** 清除指定产品的本地登录会话。 */
  async clear(productKey = this.getProductKey()): Promise<void> {
    await this.setSession(null, productKey);
  }

  /** 处理认证失效：清除本地会话并触发上层回调。 */
  async handleInvalid(
    reason: SessionInvalidReason,
    error: unknown,
    productKey = this.getProductKey(),
  ): Promise<void> {
    const key = productKey.trim();
    await this.clear(key);
    this.onInvalid?.(reason, key, error);
  }

  /** 判断指定会话的 Access Token 是否已临近过期（剩余不足 5 分钟）且存在可用 Refresh Token。 */
  shouldProactivelyRefresh(session: StoredSession | null): boolean {
    if (!session?.accessExpiresAt || !session.refreshToken) return false;
    const ts = Date.parse(session.accessExpiresAt);
    if (Number.isNaN(ts)) return false;
    return ts - Date.now() <= PROACTIVE_REFRESH_WINDOW_MS;
  }

  /** 订阅会话变更事件，返回取消订阅函数。 */
  onChange(listener: SessionChangeListener): () => void {
    this.listeners.add(listener);
    return () => {
      this.listeners.delete(listener);
    };
  }

  /** 释放存储事件监听等资源。 */
  dispose(): void {
    this.unsubscribeStorage?.();
    this.listeners.clear();
  }

  private emitChange(session: StoredSession | null, productKey: string): void {
    for (const listener of this.listeners) {
      listener(session, productKey);
    }
  }
}
