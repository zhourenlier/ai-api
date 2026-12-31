/**
 * 模块说明：Web 客户端 SDK 平台无关传输层，封装统一信封解包、双 Token 提前/单飞刷新重放与 503 维护态识别。
 */
import { decryptIncomingData, encryptOutgoingPayload } from './crypto';
import { SESSION_INVALID_ERROR_CODES, WebErrorCode, mapSessionInvalidReason } from './error-codes';
import { ApiError } from './errors';
import type { HttpResponse, PlatformAdapter } from '../platform/types';
import type { SessionManager } from '../session/session-manager';
import type {
  CryptoPublicKeyData,
  MaintenanceBannerContext,
  MaintenanceBannerInfo,
  RequestOptions,
  ResponseMeta,
  UserTokenPair,
} from '../types';

interface ApiEnvelope<T = unknown> {
  code: string;
  message: string;
  requestId: string;
  data: T;
}

export interface TransportConfig {
  baseUrl: string;
  platform: PlatformAdapter;
  session: SessionManager;
  getProductKey: () => string;
  encryption?: 'auto' | 'off';
  onMaintenance?: (info: MaintenanceBannerInfo, context?: MaintenanceBannerContext) => void;
  onResponse?: (meta: ResponseMeta) => void;
}

export interface InternalRequestOptions extends RequestOptions {
  method?: 'GET' | 'POST' | 'PATCH' | 'DELETE';
  body?: unknown;
  productScoped?: boolean;
  skipAutoRefresh?: boolean;
  skipEncryption?: boolean;
}

/** 创建平台无关的 HTTP 传输函数：默认直接返回解包后的 data，同时支持通过 onResponse 钩子观测 requestId。 */
export function createTransport(config: TransportConfig) {
  const baseUrl = config.baseUrl.trim().replace(/\/+$/, '');
  if (!baseUrl) {
    throw new Error('SDK baseUrl is required.');
  }
  const inflightRefreshes = new Map<string, Promise<UserTokenPair | null>>();
  let cryptoConfigCache: CryptoPublicKeyData | null = null;
  let inflightCryptoConfig: Promise<CryptoPublicKeyData | null> | null = null;

  /** 单飞拉取并缓存服务端全局加密模式与 RSA 公钥（不可用或关闭时返回 null 走明文）。 */
  async function resolveCryptoConfig(): Promise<CryptoPublicKeyData | null> {
    if (config.encryption === 'off' || !config.platform.crypto) {
      return null;
    }
    if (cryptoConfigCache) {
      return cryptoConfigCache;
    }
    if (inflightCryptoConfig) {
      return inflightCryptoConfig;
    }
    inflightCryptoConfig = executeOnce<CryptoPublicKeyData>('/api/v1/crypto/public-key', {
      method: 'GET',
      skipEncryption: true,
      skipAutoRefresh: true,
    })
      .then((env) => {
        cryptoConfigCache = env.data;
        return env.data;
      })
      .catch(() => null)
      .finally(() => {
        inflightCryptoConfig = null;
      });
    return inflightCryptoConfig;
  }

  /** 执行单次底层 HTTP 请求并完成信封校验。 */
  async function executeOnce<T>(
    path: string,
    reqOptions: InternalRequestOptions,
    overrideToken?: string,
  ): Promise<ApiEnvelope<T>> {
    const clientRequestId = config.platform.createRequestId();
    const headers: Record<string, string> = {
      Accept: 'application/json',
      'X-Request-ID': clientRequestId,
    };
    if (reqOptions.body !== undefined) {
      headers['Content-Type'] = 'application/json';
    }
    const productKey = reqOptions.productScoped
      ? reqOptions.productKey?.trim() || config.getProductKey().trim()
      : '';
    if (reqOptions.productScoped && productKey) {
      headers['X-Product-Key'] = productKey;
    }
    if (reqOptions.productScoped) {
      const deviceCode = (await config.platform.device.getDeviceCode()).trim();
      if (deviceCode) headers['X-Device-Code'] = deviceCode;
      const deviceOs = (await config.platform.device.getDeviceOs()).trim();
      if (deviceOs) headers['X-Device-Os'] = deviceOs;
      if (!reqOptions.skipAutoRefresh) {
        const stored = overrideToken ? null : await config.session.getSession(productKey);
        const token = (overrideToken ?? stored?.accessToken ?? '').trim();
        if (token) {
          headers.Authorization = `Bearer ${token}`;
        }
      }
    }

    let serializedBody =
      reqOptions.body === undefined ? undefined : JSON.stringify(reqOptions.body);
    let requestAesKey: Uint8Array | null = null;
    if (reqOptions.productScoped && !reqOptions.skipEncryption && config.platform.crypto) {
      const cryptoCfg = await resolveCryptoConfig();
      if (cryptoCfg && cryptoCfg.mode !== 'off' && cryptoCfg.publicKey) {
        const encrypted = await encryptOutgoingPayload(
          config.platform.crypto,
          cryptoCfg.publicKey,
          reqOptions.body,
        );
        Object.assign(headers, encrypted.headers);
        serializedBody = encrypted.serializedBody;
        requestAesKey = encrypted.aesKey;
      }
    }

    let response: HttpResponse;
    try {
      response = await config.platform.http.request({
        url: `${baseUrl}${path}`,
        headers,
        method: reqOptions.method ?? 'GET',
        body: serializedBody,
        signal: reqOptions.signal,
      });
    } catch (cause) {
      const aborted = isAbortError(cause);
      throw new ApiError({
        message: aborted ? 'Request was cancelled.' : 'Unable to reach the user API.',
        kind: aborted ? 'abort' : 'network',
        httpStatus: 0,
        code: aborted ? 'ABORTED' : 'NETWORK_ERROR',
        requestId: clientRequestId,
        cause,
      });
    }

    const retryAfterSeconds =
      response.status === 429
        ? parseRetryAfterSeconds(response.getHeader?.('Retry-After') ?? null)
        : null;
    const body = await parseJsonResponse(response, clientRequestId, retryAfterSeconds);
    if (!response.ok) {
      notifyMaintenanceIfNeeded(response.status, body, config.onMaintenance, {
        productKey: productKey || undefined,
      });
      throw toHttpError(response.status, body, clientRequestId, retryAfterSeconds);
    }
    if (!isApiEnvelope(body)) {
      throw new ApiError({
        message: 'The user API returned an invalid response envelope.',
        kind: 'invalid-envelope',
        httpStatus: response.status,
        code: 'INVALID_ENVELOPE',
        requestId: clientRequestId,
      });
    }
    if (body.code !== WebErrorCode.OK) {
      throw new ApiError({
        message: body.message,
        kind: 'business',
        httpStatus: response.status,
        code: body.code,
        requestId: body.requestId || clientRequestId,
      });
    }
    let resolvedData = body.data;
    if (requestAesKey && config.platform.crypto) {
      try {
        resolvedData = await decryptIncomingData(config.platform.crypto, requestAesKey, body.data);
      } catch (cause) {
        throw new ApiError({
          message: 'Unable to decrypt encrypted response payload.',
          kind: 'invalid-envelope',
          httpStatus: response.status,
          code: WebErrorCode.DECRYPT_FAILED,
          requestId: body.requestId || clientRequestId,
          cause,
        });
      }
    }
    config.onResponse?.({
      path,
      method: reqOptions.method ?? 'GET',
      requestId: body.requestId || clientRequestId,
      productKey: productKey || undefined,
    });
    return { ...body, data: resolvedData } as ApiEnvelope<T>;
  }

  /** 按产品标识隔离单飞执行双 Token 刷新，并利用平台锁与存储重读串行化跨标签页刷新。 */
  async function performRefresh(
    productKey: string,
    staleAccessToken?: string,
  ): Promise<UserTokenPair | null> {
    const refreshKey = productKey.trim() || '__default__';
    const existing = inflightRefreshes.get(refreshKey);
    if (existing) {
      return existing;
    }
    const run = async (): Promise<UserTokenPair | null> => {
      return config.platform.lock.withLock(`project_sdk_refresh_${refreshKey}`, async () => {
        const current = await config.session.hydrate(productKey);
        if (!current?.refreshToken) return null;
        if (
          staleAccessToken &&
          current.accessToken &&
          current.accessToken !== staleAccessToken &&
          !config.session.shouldProactivelyRefresh(current)
        ) {
          return {
            accessToken: current.accessToken,
            accessExpiresAt: current.accessExpiresAt ?? '',
            refreshToken: current.refreshToken,
            refreshExpiresAt: current.refreshExpiresAt ?? '',
          };
        }
        try {
          const env = await executeOnce<UserTokenPair>('/api/v1/users/token/refresh', {
            method: 'POST',
            body: { refreshToken: current.refreshToken },
            productScoped: true,
            productKey: productKey || undefined,
            skipAutoRefresh: true,
          });
          await config.session.setSession(
            {
              accessToken: env.data.accessToken,
              accessExpiresAt: env.data.accessExpiresAt,
              refreshToken: env.data.refreshToken,
              refreshExpiresAt: env.data.refreshExpiresAt,
            },
            productKey,
          );
          return env.data;
        } catch (err) {
          if (err instanceof ApiError && SESSION_INVALID_ERROR_CODES.has(err.code)) {
            await config.session.handleInvalid(mapSessionInvalidReason(err.code), err, productKey);
          }
          throw err;
        }
      });
    };
    const task = run().finally(() => {
      inflightRefreshes.delete(refreshKey);
    });
    inflightRefreshes.set(refreshKey, task);
    return task;
  }

  /** 带提前 5 分钟主动刷新与 401 TOKEN_EXPIRED 单飞重放的请求方法，直接返回 data。 */
  async function request<T>(path: string, reqOptions: InternalRequestOptions = {}): Promise<T> {
    const productKey = reqOptions.productScoped
      ? reqOptions.productKey?.trim() || config.getProductKey().trim()
      : '';
    let usedAccessToken: string | undefined;
    if (reqOptions.productScoped && !reqOptions.skipAutoRefresh) {
      const current = await config.session.getSession(productKey);
      usedAccessToken = current?.accessToken;
      if (config.session.shouldProactivelyRefresh(current)) {
        try {
          const refreshed = await performRefresh(productKey, current?.accessToken);
          if (refreshed?.accessToken) {
            usedAccessToken = refreshed.accessToken;
          }
        } catch {
          // 提前刷新失败时继续尝试原请求，交由服务端权威裁决
        }
      }
    }

    try {
      const env = await executeOnce<T>(path, reqOptions);
      return env.data;
    } catch (err) {
      if (!(err instanceof ApiError)) {
        throw err;
      }
      if (
        err.httpStatus === 400 &&
        err.code === WebErrorCode.DECRYPT_FAILED &&
        reqOptions.productScoped &&
        !reqOptions.skipEncryption &&
        config.encryption !== 'off' &&
        config.platform.crypto
      ) {
        cryptoConfigCache = null;
        const retried = await executeOnce<T>(path, reqOptions);
        return retried.data;
      }
      if (
        err.httpStatus === 401 &&
        err.code === WebErrorCode.TOKEN_EXPIRED &&
        reqOptions.productScoped &&
        !reqOptions.skipAutoRefresh
      ) {
        const refreshed = await performRefresh(productKey, usedAccessToken);
        if (refreshed?.accessToken) {
          const retried = await executeOnce<T>(path, reqOptions, refreshed.accessToken);
          return retried.data;
        }
        await config.session.handleInvalid('expired', err, productKey);
        throw err;
      }
      if (err.httpStatus === 401 && SESSION_INVALID_ERROR_CODES.has(err.code)) {
        await config.session.handleInvalid(mapSessionInvalidReason(err.code), err, productKey);
      }
      throw err;
    }
  }

  return { request, performRefresh };
}

/** 识别 503 SERVICE_MAINTENANCE 并回调通知上层展示维护遮罩。 */
function notifyMaintenanceIfNeeded(
  status: number,
  body: unknown,
  onMaintenance?: (info: MaintenanceBannerInfo, context?: MaintenanceBannerContext) => void,
  context?: MaintenanceBannerContext,
) {
  if (
    !onMaintenance ||
    status !== 503 ||
    !isApiEnvelope(body) ||
    body.code !== WebErrorCode.SERVICE_MAINTENANCE
  ) {
    return;
  }
  const detail =
    body.data && typeof body.data === 'object' ? (body.data as Partial<MaintenanceBannerInfo>) : {};
  onMaintenance(
    {
      title: typeof detail.title === 'string' && detail.title ? detail.title : '系统维护中',
      content: typeof detail.content === 'string' && detail.content ? detail.content : body.message,
      startAt: typeof detail.startAt === 'string' ? detail.startAt : null,
      endAt: typeof detail.endAt === 'string' ? detail.endAt : null,
    },
    context,
  );
}

/** 平台无关地识别请求中止异常（兼容浏览器 AbortError、uni-app 与 Node 环境）。 */
function isAbortError(cause: unknown): boolean {
  return Boolean(
    cause && typeof cause === 'object' && (cause as { name?: unknown }).name === 'AbortError',
  );
}

/** 安全解析 JSON 响应体。 */
async function parseJsonResponse(
  response: HttpResponse,
  requestId: string,
  retryAfterSeconds: number | null,
): Promise<unknown> {
  try {
    return await response.json();
  } catch (cause) {
    throw new ApiError({
      message: 'The user API returned a non-JSON response.',
      kind: 'non-json',
      httpStatus: response.status,
      code: 'NON_JSON_RESPONSE',
      requestId,
      retryAfterSeconds,
      cause,
    });
  }
}

/**
 * 解析 HTTP Retry-After 响应头（兼容正整数秒与 HTTP-date 格式），无法解析或已过期返回 null。
 */
export function parseRetryAfterSeconds(header: string | null): number | null {
  if (!header) return null;
  const trimmed = header.trim();
  if (!trimmed) return null;
  if (/^\d+$/.test(trimmed)) {
    const seconds = Number(trimmed);
    return Number.isFinite(seconds) && seconds > 0 ? Math.ceil(seconds) : null;
  }
  const targetMs = Date.parse(trimmed);
  if (Number.isNaN(targetMs)) return null;
  const diffSeconds = Math.ceil((targetMs - Date.now()) / 1000);
  return diffSeconds > 0 ? diffSeconds : null;
}

/** 判断响应对象是否符合统一响应信封格式。 */
function isApiEnvelope(value: unknown): value is ApiEnvelope {
  if (!value || typeof value !== 'object') return false;
  const env = value as Partial<ApiEnvelope>;
  return (
    typeof env.code === 'string' &&
    typeof env.message === 'string' &&
    typeof env.requestId === 'string' &&
    'data' in env
  );
}

/** 将 HTTP 非 2xx 响应转换为标准 ApiError。 */
function toHttpError(
  status: number,
  body: unknown,
  fallbackRequestId: string,
  retryAfterSeconds: number | null,
): ApiError {
  const env = isApiEnvelope(body) ? body : undefined;
  const kind =
    status === 401
      ? 'unauthorized'
      : status === 403
        ? 'forbidden'
        : status === 429
          ? 'rate-limited'
          : status >= 500
            ? 'server'
            : 'http';
  return new ApiError({
    message: env?.message ?? `The user API request failed with HTTP ${status}.`,
    kind,
    httpStatus: status,
    code: env?.code ?? `HTTP_${status}`,
    requestId: env?.requestId || fallbackRequestId,
    retryAfterSeconds,
  });
}
