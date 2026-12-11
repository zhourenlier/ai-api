export type ApiErrorKind =
  | 'abort'
  | 'network'
  | 'non-json'
  | 'invalid-envelope'
  | 'unauthorized'
  | 'forbidden'
  | 'server'
  | 'http'
  | 'business';

export interface ApiErrorOptions {
  message: string;
  kind: ApiErrorKind;
  httpStatus: number;
  code: string;
  requestId?: string;
  cause?: unknown;
}

export class ApiError extends Error {
  readonly kind: ApiErrorKind;
  readonly httpStatus: number;
  readonly code: string;
  readonly requestId?: string;

  constructor(options: ApiErrorOptions) {
    super(options.message, options.cause === undefined ? undefined : { cause: options.cause });
    this.name = 'ApiError';
    this.kind = options.kind;
    this.httpStatus = options.httpStatus;
    this.code = options.code;
    this.requestId = options.requestId;
  }
}
