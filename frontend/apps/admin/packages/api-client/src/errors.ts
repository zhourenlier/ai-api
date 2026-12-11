export class ApiError extends Error {
  readonly httpStatus: number;
  readonly code: string;
  readonly requestId: string;

  constructor(options: { message: string; httpStatus: number; code: string; requestId: string }) {
    super(options.message);
    this.name = 'ApiError';
    this.httpStatus = options.httpStatus;
    this.code = options.code;
    this.requestId = options.requestId;
  }
}

export function isApiError(error: unknown): error is ApiError {
  return error instanceof ApiError;
}
