/**
 * 模块说明：Web 客户端 SDK 浏览器平台默认适配器（唯一允许直接访问 localStorage / navigator / window 的模块）。
 */
import type {
  CryptoAdapter,
  DeviceProvider,
  HttpClient,
  LockAdapter,
  PlatformAdapter,
  StorageAdapter,
} from './types';
import { createWebCryptoAdapter } from './webcrypto';

const DEFAULT_DEVICE_CODE_KEY = 'project_web_device_code';

export interface BrowserPlatformOptions {
  /** 自定义设备码持久化键名。 */
  deviceCodeStorageKey?: string;
  /** 自定义平台无关 HTTP 客户端实现（优先级高于 fetcher）。 */
  http?: HttpClient;
  /** 自定义 fetch 实现（默认为 globalThis.fetch）。 */
  fetcher?: typeof fetch;
  /** 自定义密码学适配器（默认使用标准 WebCrypto）。 */
  crypto?: CryptoAdapter;
}

/** 将标准 Fetch API 包装为平台无关的 HttpClient 接口。 */
function createFetchHttpClient(fetcher: typeof fetch): HttpClient {
  return {
    async request(req) {
      const response = await fetcher(req.url, {
        method: req.method,
        headers: req.headers,
        body: req.body,
        signal: req.signal,
      });
      return {
        status: response.status,
        ok: response.ok,
        json: () => response.json(),
      };
    },
  };
}

/** 生成默认随机标识，优先使用 Web Crypto API。 */
function generateUUID(prefix: string): string {
  if (typeof globalThis.crypto?.randomUUID === 'function') {
    return `${prefix}-${globalThis.crypto.randomUUID()}`;
  }
  return `${prefix}-${Date.now()}-${Math.random().toString(16).slice(2)}`;
}

/** 根据浏览器 User-Agent 推断客户端操作系统枚举名。 */
function detectBrowserOs(): string {
  const ua =
    typeof globalThis.navigator?.userAgent === 'string' ? globalThis.navigator.userAgent : '';
  if (!ua) return 'web';
  const lower = ua.toLowerCase();
  if (lower.includes('harmonyos') || lower.includes('openharmony')) return 'harmony';
  if (lower.includes('android')) return 'android';
  if (lower.includes('iphone') || lower.includes('ipad') || lower.includes('ipod')) return 'ios';
  if (lower.includes('windows')) return 'windows';
  if (lower.includes('mac os x') || lower.includes('macintosh')) return 'macos';
  return 'web';
}

/** 创建基于浏览器 localStorage 的容错异步存储适配器（隐私模式自动降级为内存 Map）。 */
function createBrowserStorage(): StorageAdapter {
  const memoryFallback = new Map<string, string>();
  return {
    getItem(key: string): string | null {
      try {
        return globalThis.localStorage?.getItem(key) ?? memoryFallback.get(key) ?? null;
      } catch {
        return memoryFallback.get(key) ?? null;
      }
    },
    setItem(key: string, value: string): void {
      memoryFallback.set(key, value);
      try {
        globalThis.localStorage?.setItem(key, value);
      } catch {
        // 隐私模式保留内存态
      }
    },
    removeItem(key: string): void {
      memoryFallback.delete(key);
      try {
        globalThis.localStorage?.removeItem(key);
      } catch {
        // 忽略不可写存储
      }
    },
    subscribe(listener: (key: string | null) => void): () => void {
      if (typeof globalThis.addEventListener !== 'function') {
        return () => {};
      }
      const handler = (event: StorageEvent) => {
        listener(event.key);
      };
      globalThis.addEventListener('storage', handler);
      return () => {
        globalThis.removeEventListener?.('storage', handler);
      };
    },
  };
}

/** 创建基于 Web Locks API 的跨标签页互斥锁适配器，不支持时自动退化为直接执行。 */
function createBrowserLock(): LockAdapter {
  return {
    async withLock<T>(name: string, task: () => Promise<T>): Promise<T> {
      const locks = (
        globalThis.navigator as
          | { locks?: { request: <R>(lockName: string, cb: () => Promise<R>) => Promise<R> } }
          | undefined
      )?.locks;
      if (locks && typeof locks.request === 'function') {
        return locks.request(name, task);
      }
      return task();
    },
  };
}

/** 创建浏览器端设备码持久化与平台识别提供器。 */
function createBrowserDevice(storage: StorageAdapter, storageKey: string): DeviceProvider {
  let cachedCode = '';
  return {
    async getDeviceCode(): Promise<string> {
      const stored = (await storage.getItem(storageKey))?.trim();
      if (stored) {
        cachedCode = stored;
        return stored;
      }
      if (!cachedCode) {
        cachedCode = generateUUID('web');
        await storage.setItem(storageKey, cachedCode);
      }
      return cachedCode;
    },
    async regenerateDeviceCode(): Promise<string> {
      cachedCode = generateUUID('web');
      await storage.setItem(storageKey, cachedCode);
      return cachedCode;
    },
    getDeviceOs(): string {
      return detectBrowserOs();
    },
  };
}

/** 创建标准浏览器平台适配器，供 Vue/React/原生 H5 应用直接接入。 */
export function createBrowserPlatform(options: BrowserPlatformOptions = {}): PlatformAdapter {
  const storage = createBrowserStorage();
  const deviceKey = options.deviceCodeStorageKey?.trim() || DEFAULT_DEVICE_CODE_KEY;
  let http = options.http;
  if (!http) {
    const fetcher = options.fetcher ?? globalThis.fetch?.bind(globalThis);
    if (!fetcher) {
      throw new Error(
        'An HttpClient or fetch implementation is required to create the browser platform adapter.',
      );
    }
    http = createFetchHttpClient(fetcher);
  }
  return {
    storage,
    lock: createBrowserLock(),
    device: createBrowserDevice(storage, deviceKey),
    http,
    crypto: options.crypto ?? createWebCryptoAdapter(),
    createRequestId: () => generateUUID('req'),
  };
}
