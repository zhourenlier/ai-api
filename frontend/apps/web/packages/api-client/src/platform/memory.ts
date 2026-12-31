/**
 * 模块说明：Web 客户端 SDK 内存平台适配器，用于单元测试、Node 脚本或 SSR 无浏览器全局对象环境。
 */
import type { CryptoAdapter, HttpClient, PlatformAdapter } from './types';
import { createWebCryptoAdapter } from './webcrypto';

/** 将标准 Fetch 实现包装为平台无关的 HttpClient 接口，供浏览器与内存平台适配器复用。 */
export function createFetchHttpClient(fetcher: typeof fetch): HttpClient {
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
        getHeader: (name: string) => response.headers?.get(name) ?? null,
      };
    },
  };
}

export interface MemoryPlatformOptions {
  deviceCode?: string;
  deviceOs?: string;
  /** 平台无关 HTTP 客户端（优先级高于 fetcher，完全不依赖全局 fetch）。 */
  http?: HttpClient;
  /** 可选 fetch 实现，用于便捷接入标准测试桩或 Node fetch。 */
  fetcher?: typeof fetch;
  /** 可选密码学适配器（默认在支持 WebCrypto 的环境自动启用）。 */
  crypto?: CryptoAdapter;
  createRequestId?: () => string;
}

/** 创建完全脱离浏览器全局对象的内存平台适配器。 */
export function createMemoryPlatform(options: MemoryPlatformOptions = {}): PlatformAdapter {
  const store = new Map<string, string>();
  let deviceCode = options.deviceCode?.trim() || `mem-${Date.now()}`;
  const deviceOs = options.deviceOs?.trim() || 'web';
  let seq = 0;

  let http = options.http;
  if (!http) {
    const fetcher = options.fetcher ?? globalThis.fetch;
    if (!fetcher) {
      throw new Error(
        'An HttpClient or fetch implementation is required to create the memory platform adapter.',
      );
    }
    http = createFetchHttpClient(fetcher);
  }

  return {
    storage: {
      getItem: (key) => store.get(key) ?? null,
      setItem: (key, value) => {
        store.set(key, value);
      },
      removeItem: (key) => {
        store.delete(key);
      },
    },
    lock: {
      withLock: (_name, task) => task(),
    },
    device: {
      getDeviceCode: () => deviceCode,
      regenerateDeviceCode: () => {
        seq += 1;
        deviceCode = `mem-${Date.now()}-${seq}`;
        return deviceCode;
      },
      getDeviceOs: () => deviceOs,
    },
    http,
    crypto: options.crypto ?? createWebCryptoAdapter(),
    createRequestId:
      options.createRequestId ??
      (() => {
        seq += 1;
        return `mem-req-${seq}`;
      }),
  };
}
