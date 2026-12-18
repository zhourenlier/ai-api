/**
 * 模块说明：用户端 Web 私有 API Client 传输层，统一注入 X-Request-ID、X-Product-Key 并识别 503 维护态响应。
 */
import { ApiError } from './errors';
import type {
  MaintenanceBannerContext,
  MaintenanceBannerInfo,
  PublicClientOptions,
  PublicRequestOptions,
} from './types';

interface ApiEnvelope {
  code: string;
  message: string;
  requestId: string;
  data: unknown;
}

const successCode = 'OK';

/** 创建用户端 HTTP 传输函数，自动注入产品标识并在收到 503 SERVICE_MAINTENANCE 时通知上层维护态。 */
export function createPublicTransport(options: PublicClientOptions) {
  const baseUrl = trimTrailingSlash(options.baseUrl);
  const fetcher = options.fetcher ?? globalThis.fetch;
  const createRequestId = options.createRequestId ?? defaultRequestId;

  if (!baseUrl) {
    throw new Error('Public API baseUrl is required.');
  }

  if (!fetcher) {
    throw new Error('A fetch implementation is required to create the public API client.');
  }

  async function request<T extends ApiEnvelope>(
    path: string,
    requestOptions: PublicRequestOptions = {},
  ): Promise<T> {
    const clientRequestId = createRequestId();
    const headers: Record<string, string> = {
      Accept: 'application/json',
      'X-Request-ID': clientRequestId,
    };
    if (requestOptions.body !== undefined) {
      headers['Content-Type'] = 'application/json';
    }
    const resolvedProductKey = requestOptions.productScoped
      ? requestOptions.productKey?.trim() ||
        options.getProductKey?.()?.trim() ||
        options.productKey?.trim() ||
        ''
      : '';
    if (requestOptions.productScoped && resolvedProductKey) {
      headers['X-Product-Key'] = resolvedProductKey;
    }
    if (requestOptions.productScoped) {
      const deviceCode = options.getDeviceCode?.()?.trim();
      if (deviceCode) {
        headers['X-Device-Code'] = deviceCode;
      }
      const deviceOs = options.getDeviceOs?.()?.trim() || detectDeviceOs();
      if (deviceOs) {
        headers['X-Device-Os'] = deviceOs;
      }
      const token = options.getAccessToken?.()?.trim();
      if (token) {
        headers.Authorization = `Bearer ${token}`;
      }
    }

    let response: Response;
    try {
      response = await fetcher(`${baseUrl}${path}`, {
        headers,
        method: requestOptions.method ?? 'GET',
        body: requestOptions.body === undefined ? undefined : JSON.stringify(requestOptions.body),
        signal: requestOptions.signal,
      });
    } catch (cause) {
      throw new ApiError({
        message: isAbortError(cause) ? 'Request was cancelled.' : 'Unable to reach the user API.',
        kind: isAbortError(cause) ? 'abort' : 'network',
        httpStatus: 0,
        code: isAbortError(cause) ? 'ABORTED' : 'NETWORK_ERROR',
        requestId: clientRequestId,
        cause,
      });
    }

    const body = await parseResponse(response, clientRequestId);

    if (!response.ok) {
      notifyMaintenanceIfNeeded(response.status, body, options.onMaintenance, {
        productKey: resolvedProductKey || undefined,
      });
      throw toHttpError(response.status, body, clientRequestId);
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

    if (body.code !== successCode) {
      throw new ApiError({
        message: body.message,
        kind: 'business',
        httpStatus: response.status,
        code: body.code,
        requestId: body.requestId || clientRequestId,
      });
    }

    return body as T;
  }

  return request;
}

/** 识别 503 SERVICE_MAINTENANCE 响应并解析维护公告详情回调给前端展示。 */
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
    body.code !== 'SERVICE_MAINTENANCE'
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

/** 根据浏览器 User-Agent 推断客户端操作系统平台，无法识别时回退为 web。 */
function detectDeviceOs(): string {
  const ua =
    typeof globalThis.navigator?.userAgent === 'string' ? globalThis.navigator.userAgent : '';
  if (!ua) {
    return 'web';
  }
  const lower = ua.toLowerCase();
  if (lower.includes('harmonyos') || lower.includes('openharmony')) {
    return 'harmony';
  }
  if (lower.includes('android')) {
    return 'android';
  }
  if (lower.includes('iphone') || lower.includes('ipad') || lower.includes('ipod')) {
    return 'ios';
  }
  if (lower.includes('windows')) {
    return 'windows';
  }
  if (lower.includes('mac os x') || lower.includes('macintosh')) {
    return 'macos';
  }
  return 'web';
}

/** 去除基础地址尾部多余斜杠。 */
function trimTrailingSlash(value: string): string {
  return value.trim().replace(/\/+$/, '');
}

/** 生成默认客户端请求追踪 ID。 */
function defaultRequestId(): string {
  if (typeof globalThis.crypto?.randomUUID === 'function') {
    return globalThis.crypto.randomUUID();
  }
  return `web-${Date.now()}-${Math.random().toString(16).slice(2)}`;
}

/** 判断异常是否为主动取消请求触发的 AbortError。 */
function isAbortError(cause: unknown): boolean {
  return cause instanceof DOMException ? cause.name === 'AbortError' : false;
}

/** 解析 JSON 响应体，非 JSON 时抛出统一的 NON_JSON_RESPONSE 错误。 */
async function parseResponse(response: Response, requestId: string): Promise<unknown> {
  try {
    return await response.json();
  } catch (cause) {
    throw new ApiError({
      message: 'The user API returned a non-JSON response.',
      kind: 'non-json',
      httpStatus: response.status,
      code: 'NON_JSON_RESPONSE',
      requestId,
      cause,
    });
  }
}

/** 校验响应体是否满足系统统一信封结构。 */
function isApiEnvelope(value: unknown): value is ApiEnvelope {
  if (!value || typeof value !== 'object') {
    return false;
  }
  const envelope = value as Partial<ApiEnvelope>;
  return (
    typeof envelope.code === 'string' &&
    typeof envelope.message === 'string' &&
    typeof envelope.requestId === 'string' &&
    'data' in envelope
  );
}

/** 将 HTTP 非 2xx 响应转换为统一的 ApiError 实例。 */
function toHttpError(status: number, body: unknown, fallbackRequestId: string): ApiError {
  const envelope = isApiEnvelope(body) ? body : undefined;
  const kind =
    status === 401
      ? 'unauthorized'
      : status === 403
        ? 'forbidden'
        : status >= 500
          ? 'server'
          : 'http';

  return new ApiError({
    message: envelope?.message ?? `The user API request failed with HTTP ${status}.`,
    kind,
    httpStatus: status,
    code: envelope?.code ?? `HTTP_${status}`,
    requestId: envelope?.requestId || fallbackRequestId,
  });
}
