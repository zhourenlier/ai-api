export class ApiError extends Error {
  readonly httpStatus: number;
  readonly code: string;
  readonly requestId: string;
  readonly retryAfterSeconds: number | null;

  constructor(options: {
    message: string;
    httpStatus: number;
    code: string;
    requestId: string;
    retryAfterSeconds?: number | null;
  }) {
    super(options.message);
    this.name = 'ApiError';
    this.httpStatus = options.httpStatus;
    this.code = options.code;
    this.requestId = options.requestId;
    this.retryAfterSeconds = options.retryAfterSeconds ?? null;
  }

  /** 判断当前异常是否为服务端 HTTP 429 限流或配额超限响应。 */
  get isRateLimited(): boolean {
    return this.httpStatus === 429;
  }
}

export function isApiError(error: unknown): error is ApiError {
  return error instanceof ApiError;
}
