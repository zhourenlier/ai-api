import { ApiError } from './errors';
import type { Envelope, CreateAdminClientOptions, ClientRequestOptions } from './types';

function createDefaultRequestId() {
  if (typeof globalThis.crypto?.randomUUID === 'function') return globalThis.crypto.randomUUID();
  return `admin-${Date.now()}-${Math.random().toString(16).slice(2)}`;
}

function normalizeBaseUrl(baseUrl: string) {
  return baseUrl.replace(/\/+$/, '');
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

function isEnvelope(value: unknown): value is Envelope<unknown> {
  if (!value || typeof value !== 'object') return false;
  const candidate = value as Record<string, unknown>;
  return (
    typeof candidate.code === 'string' &&
    typeof candidate.message === 'string' &&
    typeof candidate.requestId === 'string' &&
    Object.hasOwn(candidate, 'data')
  );
}

export function createAdminTransport(options: CreateAdminClientOptions) {
  const baseUrl = normalizeBaseUrl(options.baseUrl);
  const fetchImpl = options.fetch ?? globalThis.fetch.bind(globalThis);
  const createRequestId = options.createRequestId ?? createDefaultRequestId;

  async function request<T>(path: string, requestOptions: ClientRequestOptions = {}): Promise<T> {
    const requestId = createRequestId();
    const headers = new Headers();
    headers.set('Accept', 'application/json');
    headers.set('X-Request-ID', requestId);
    if (requestOptions.body !== undefined) headers.set('Content-Type', 'application/json');
    if (requestOptions.authenticated) {
      const token = options.getAccessToken?.();
      if (token) headers.set('Authorization', `Bearer ${token}`);
    }
    if (requestOptions.productScoped) {
      const productKey = options.getProductKey?.();
      if (productKey) headers.set('X-Product-Key', productKey);
    }

    let response: Response;
    try {
      response = await fetchImpl(`${baseUrl}${path}`, {
        method: requestOptions.method ?? 'GET',
        headers,
        body: requestOptions.body === undefined ? undefined : JSON.stringify(requestOptions.body),
        signal: requestOptions.signal,
      });
    } catch (cause) {
      const aborted = cause instanceof Error && cause.name === 'AbortError';
      throw new ApiError({
        message: aborted ? '请求已取消' : '网络连接失败，请稍后重试',
        httpStatus: 0,
        code: aborted ? 'REQUEST_ABORTED' : 'NETWORK_ERROR',
        requestId,
      });
    }

    const notifyUnauthorized = (error: ApiError) => {
      if (requestOptions.authenticated && response.status === 401) {
        options.onUnauthorized?.(error);
      }
      return error;
    };

    const retryAfterSeconds =
      response.status === 429 ? parseRetryAfterSeconds(response.headers.get('Retry-After')) : null;

    let parsed: unknown;
    try {
      parsed = await response.json();
    } catch {
      throw notifyUnauthorized(
        new ApiError({
          message: '服务返回了无法识别的响应',
          httpStatus: response.status,
          code: 'INVALID_RESPONSE',
          requestId,
          retryAfterSeconds,
        }),
      );
    }

    if (!isEnvelope(parsed)) {
      throw notifyUnauthorized(
        new ApiError({
          message: '服务返回了不符合契约的响应',
          httpStatus: response.status,
          code: 'INVALID_ENVELOPE',
          requestId,
          retryAfterSeconds,
        }),
      );
    }

    if (!response.ok || parsed.code !== 'OK') {
      const error = new ApiError({
        message: parsed.message || '请求失败，请稍后重试',
        httpStatus: response.status,
        code: parsed.code || `HTTP_${response.status}`,
        requestId: parsed.requestId || requestId,
        retryAfterSeconds,
      });
      throw notifyUnauthorized(error);
    }

    return parsed.data as T;
  }

  return request;
}
