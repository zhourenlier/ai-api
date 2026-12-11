import { ApiError } from './errors';
import type { PublicClientOptions, PublicRequestOptions } from './types';

interface ApiEnvelope {
  code: string;
  message: string;
  requestId: string;
  data: unknown;
}

const successCode = 'OK';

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
    let response: Response;

    try {
      response = await fetcher(`${baseUrl}${path}`, {
        headers: {
          Accept: 'application/json',
          'X-Request-ID': clientRequestId,
        },
        method: 'GET',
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

function trimTrailingSlash(value: string): string {
  return value.trim().replace(/\/+$/, '');
}

function defaultRequestId(): string {
  if (typeof globalThis.crypto?.randomUUID === 'function') {
    return globalThis.crypto.randomUUID();
  }

  return `web-${Date.now()}-${Math.random().toString(16).slice(2)}`;
}

function isAbortError(cause: unknown): boolean {
  return cause instanceof DOMException ? cause.name === 'AbortError' : false;
}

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
