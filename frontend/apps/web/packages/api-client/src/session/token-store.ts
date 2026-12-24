/**
 * 模块说明：按 productKey 物理隔离的双 Token 存储器，完全基于异步 StorageAdapter 实现。
 */
import type { StorageAdapter } from '../platform/types';

const DEFAULT_SESSION_PREFIX = 'project_sdk_session:';

/** 持久化保存的单个产品双 Token 会话结构。 */
export interface StoredSession {
  accessToken: string;
  accessExpiresAt?: string;
  refreshToken?: string;
  refreshExpiresAt?: string;
}

/** 按 productKey 隔离存储与读取双 Token 的存储封装。 */
export class TokenStore {
  private readonly storage: StorageAdapter;
  private readonly prefix: string;

  constructor(storage: StorageAdapter, prefix = DEFAULT_SESSION_PREFIX) {
    this.storage = storage;
    this.prefix = prefix;
  }

  /** 返回指定产品对应的完整存储键名。 */
  keyOf(productKey: string): string {
    return `${this.prefix}${productKey.trim()}`;
  }

  /** 异步读取指定产品的双 Token 会话。 */
  async load(productKey: string): Promise<StoredSession | null> {
    const key = productKey.trim();
    if (!key) return null;
    try {
      const raw = await this.storage.getItem(this.keyOf(key));
      if (!raw) return null;
      const parsed = JSON.parse(raw) as Partial<StoredSession>;
      if (typeof parsed.accessToken !== 'string' || !parsed.accessToken.trim()) {
        return null;
      }
      return {
        accessToken: parsed.accessToken.trim(),
        accessExpiresAt: parsed.accessExpiresAt,
        refreshToken: parsed.refreshToken?.trim() || undefined,
        refreshExpiresAt: parsed.refreshExpiresAt,
      };
    } catch {
      return null;
    }
  }

  /** 异步持久化或清除指定产品的双 Token 会话。 */
  async save(productKey: string, session: StoredSession | null): Promise<void> {
    const key = productKey.trim();
    if (!key) return;
    const storageKey = this.keyOf(key);
    if (session && session.accessToken.trim()) {
      await this.storage.setItem(storageKey, JSON.stringify(session));
    } else {
      await this.storage.removeItem(storageKey);
    }
  }
}
