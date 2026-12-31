/**
 * 模块说明：Web 客户端 SDK 平台抽象接口，隔离浏览器、uni-app/小程序与 Node 环境的存储、锁、设备信息与 HTTP 实现。
 */

/** 异步键值存储适配器（兼容 localStorage、uni.getStorage/setStorage 及内存存储）。 */
export interface StorageAdapter {
  getItem(key: string): string | null | Promise<string | null>;
  setItem(key: string, value: string): void | Promise<void>;
  removeItem(key: string): void | Promise<void>;
  /** 可选：监听跨标签页存储变更，返回取消监听函数。 */
  subscribe?(listener: (key: string | null) => void): () => void;
}

/** 跨上下文互斥锁适配器（用于多标签页或并发刷新串行化）。 */
export interface LockAdapter {
  withLock<T>(name: string, task: () => Promise<T>): Promise<T>;
}

/** 设备标识与操作系统平台提供器。 */
export interface DeviceProvider {
  getDeviceCode(): string | Promise<string>;
  regenerateDeviceCode(): string | Promise<string>;
  getDeviceOs(): string | Promise<string>;
}

/** 平台无关 HTTP 请求描述（适配 fetch、uni.request、wx.request 等多端网络层）。 */
export interface HttpRequest {
  url: string;
  method: 'GET' | 'POST' | 'PATCH' | 'DELETE';
  headers: Record<string, string>;
  body?: string;
  signal?: AbortSignal;
}

/** 平台无关 HTTP 响应描述。 */
export interface HttpResponse {
  status: number;
  ok: boolean;
  json(): Promise<unknown>;
  /** 可选：按名称（大小写不敏感）读取响应头，如 Retry-After。 */
  getHeader?(name: string): string | null;
}

/** 平台无关 HTTP 客户端接口。 */
export interface HttpClient {
  request(req: HttpRequest): Promise<HttpResponse>;
}

/** 平台无关密码学适配器（用于 RSA-OAEP-2048 + AES-256-GCM 自动透明加解密，uni-app/小程序可按此注入）。 */
export interface CryptoAdapter {
  randomBytes(length: number): Uint8Array;
  rsaOaepEncrypt(publicKeyPem: string, plaintext: Uint8Array): Promise<Uint8Array>;
  aesGcmEncrypt(key: Uint8Array, iv: Uint8Array, plaintext: Uint8Array): Promise<Uint8Array>;
  aesGcmDecrypt(key: Uint8Array, iv: Uint8Array, ciphertext: Uint8Array): Promise<Uint8Array>;
}

/** 平台运行时适配器集合：移植到不同端（浏览器 / uni-app / Node）只需替换此对象。 */
export interface PlatformAdapter {
  storage: StorageAdapter;
  lock: LockAdapter;
  device: DeviceProvider;
  http: HttpClient;
  crypto?: CryptoAdapter;
  createRequestId: () => string;
}
