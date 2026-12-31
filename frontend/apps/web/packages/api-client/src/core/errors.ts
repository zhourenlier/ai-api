/**
 * 模块说明：Web 客户端 SDK 统一错误类，封装网络异常、HTTP 异常与业务错误码及 requestId。
 */

export type ApiErrorKind =
  | 'abort'
  | 'business'
  | 'forbidden'
  | 'http'
  | 'invalid-envelope'
  | 'network'
  | 'non-json'
  | 'rate-limited'
  | 'server'
  | 'unauthorized';

export interface ApiErrorOptions {
  message: string;
  kind: ApiErrorKind;
  httpStatus: number;
  code: string;
  requestId: string;
  retryAfterSeconds?: number | null;
  cause?: unknown;
}

/** 用户端 API 请求统一抛出的强类型错误对象。 */
export class ApiError extends Error {
  readonly kind: ApiErrorKind;
  readonly httpStatus: number;
  readonly code: string;
  readonly requestId: string;
  readonly retryAfterSeconds: number | null;
  readonly cause?: unknown;

  constructor(options: ApiErrorOptions) {
    super(options.message);
    this.name = 'ApiError';
    this.kind = options.kind;
    this.httpStatus = options.httpStatus;
    this.code = options.code;
    this.requestId = options.requestId;
    this.retryAfterSeconds = options.retryAfterSeconds ?? null;
    this.cause = options.cause;
  }

  /** 判断当前异常是否为服务端 HTTP 429 限流或配额超限响应。 */
  get isRateLimited(): boolean {
    return this.httpStatus === 429;
  }
}

/** 类型守卫：判断未知异常是否为 SDK 抛出的 ApiError 实例。 */
export function isApiError(error: unknown): error is ApiError {
  return error instanceof ApiError;
}
