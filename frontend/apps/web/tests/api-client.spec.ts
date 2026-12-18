import { afterEach, describe, expect, it, vi } from 'vitest';
import { ApiError, createPublicClient } from '../packages/api-client/src';

function jsonResponse(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

function fetchMock() {
  return vi.fn<typeof fetch>();
}

afterEach(() => {
  vi.restoreAllMocks();
});

describe('Web private API client', () => {
  it('returns the health envelope and sends an application-scoped request id', async () => {
    const response = {
      code: 'OK',
      message: 'healthy',
      requestId: 'server-health',
      data: { service: 'api' as const },
    };
    const fetcher = fetchMock().mockResolvedValue(jsonResponse(response));
    const client = createPublicClient({
      baseUrl: '  http://localhost:8000/// ',
      fetcher,
      createRequestId: () => 'client-health',
    });

    await expect(client.getHealth()).resolves.toEqual(response);

    expect(fetcher).toHaveBeenCalledOnce();
    const [url, init] = fetcher.mock.calls[0]!;
    const headers = new Headers(init?.headers);
    expect(url).toBe('http://localhost:8000/api/v1/health');
    expect(init?.method).toBe('GET');
    expect(headers.get('Accept')).toBe('application/json');
    expect(headers.get('X-Request-ID')).toBe('client-health');
    expect(headers.get('Authorization')).toBeNull();
  });

  it.each([
    {
      name: '401',
      status: 401,
      body: {
        code: 'UNAUTHORIZED',
        message: 'authentication required',
        requestId: 'server-401',
        data: null,
      },
      expected: {
        kind: 'unauthorized',
        httpStatus: 401,
        code: 'UNAUTHORIZED',
        requestId: 'server-401',
      },
    },
    {
      name: '403',
      status: 403,
      body: {
        code: 'FORBIDDEN',
        message: 'permission denied',
        requestId: 'server-403',
        data: null,
      },
      expected: {
        kind: 'forbidden',
        httpStatus: 403,
        code: 'FORBIDDEN',
        requestId: 'server-403',
      },
    },
    {
      name: '500',
      status: 500,
      body: {
        code: 'INTERNAL_ERROR',
        message: 'dependency failed',
        requestId: 'server-500',
        data: null,
      },
      expected: {
        kind: 'server',
        httpStatus: 500,
        code: 'INTERNAL_ERROR',
        requestId: 'server-500',
      },
    },
  ])('classifies HTTP $name envelopes', async ({ status, body, expected }) => {
    const client = createPublicClient({
      baseUrl: 'http://localhost:8000',
      fetcher: fetchMock().mockResolvedValue(jsonResponse(body, status)),
      createRequestId: () => 'client-fallback',
    });

    await expect(client.getHealth()).rejects.toMatchObject(expected);
  });

  it('classifies a successful HTTP response with a business error code', async () => {
    const client = createPublicClient({
      baseUrl: 'http://localhost:8000',
      fetcher: fetchMock().mockResolvedValue(
        jsonResponse({
          code: 'HEALTH_DEGRADED',
          message: 'service is degraded',
          requestId: 'server-business',
          data: null,
        }),
      ),
      createRequestId: () => 'client-business',
    });

    await expect(client.getHealth()).rejects.toMatchObject({
      kind: 'business',
      httpStatus: 200,
      code: 'HEALTH_DEGRADED',
      requestId: 'server-business',
    });
  });

  it('classifies invalid envelopes and non-JSON responses', async () => {
    const invalidEnvelope = createPublicClient({
      baseUrl: 'http://localhost:8000',
      fetcher: fetchMock().mockResolvedValue(jsonResponse({ message: 'missing fields' })),
      createRequestId: () => 'client-invalid',
    });
    await expect(invalidEnvelope.getHealth()).rejects.toMatchObject({
      kind: 'invalid-envelope',
      httpStatus: 200,
      code: 'INVALID_ENVELOPE',
      requestId: 'client-invalid',
    });

    const nonJson = createPublicClient({
      baseUrl: 'http://localhost:8000',
      fetcher: fetchMock().mockResolvedValue(
        new Response('<html>bad gateway</html>', { status: 502 }),
      ),
      createRequestId: () => 'client-non-json',
    });
    await expect(nonJson.getHealth()).rejects.toMatchObject({
      kind: 'non-json',
      httpStatus: 502,
      code: 'NON_JSON_RESPONSE',
      requestId: 'client-non-json',
    });
  });

  it('classifies network and aborted requests and forwards the signal', async () => {
    const controller = new AbortController();
    const networkFetcher = fetchMock().mockRejectedValue(new TypeError('offline'));
    const network = createPublicClient({
      baseUrl: 'http://localhost:8000',
      fetcher: networkFetcher,
      createRequestId: () => 'client-network',
    });

    await expect(network.getHealth({ signal: controller.signal })).rejects.toMatchObject({
      kind: 'network',
      httpStatus: 0,
      code: 'NETWORK_ERROR',
      requestId: 'client-network',
    });
    expect(networkFetcher.mock.calls[0]?.[1]?.signal).toBe(controller.signal);

    const abort = new DOMException('aborted', 'AbortError');
    const aborted = createPublicClient({
      baseUrl: 'http://localhost:8000',
      fetcher: fetchMock().mockRejectedValue(abort),
      createRequestId: () => 'client-abort',
    });
    await expect(aborted.getHealth()).rejects.toMatchObject({
      kind: 'abort',
      httpStatus: 0,
      code: 'ABORTED',
      requestId: 'client-abort',
    });
  });

  it('rejects missing transport configuration before a request', () => {
    expect(() => createPublicClient({ baseUrl: ' /// ', fetcher: fetchMock() })).toThrow(
      'baseUrl is required',
    );
  });

  it('exposes typed API errors', () => {
    const error = new ApiError({
      message: 'failed',
      kind: 'server',
      httpStatus: 500,
      code: 'INTERNAL_ERROR',
      requestId: 'request-id',
    });

    expect(error).toBeInstanceOf(Error);
    expect(error.name).toBe('ApiError');
  });

  it('resolves X-Product-Key dynamically and forwards productKey in 503 maintenance callback', async () => {
    let activeKey = 'test';
    const onMaintenance = vi.fn();
    const fetcher = fetchMock()
      .mockResolvedValueOnce(
        jsonResponse({
          code: 'OK',
          message: 'accepted',
          requestId: 'req-evt-1',
          data: { messageId: 'm1', eventType: 6, deviceCode: 'dev-1', accepted: true },
        }),
      )
      .mockResolvedValueOnce(
        jsonResponse(
          {
            code: 'SERVICE_MAINTENANCE',
            message: 'maintaining',
            requestId: 'req-maint-1',
            data: { title: '维护中', content: '升级中' },
          },
          503,
        ),
      );
    const client = createPublicClient({
      baseUrl: 'http://localhost:8000',
      fetcher,
      getProductKey: () => activeKey,
      getDeviceCode: () => 'dev-1',
      onMaintenance,
    });

    await client.reportEvent({ source: 'default', eventType: 6 });
    expect(new Headers(fetcher.mock.calls[0]?.[1]?.headers).get('X-Product-Key')).toBe('test');

    activeKey = 'app_alpha';
    await expect(client.reportEvent({ source: 'default', eventType: 6 })).rejects.toMatchObject({
      httpStatus: 503,
      code: 'SERVICE_MAINTENANCE',
    });
    expect(new Headers(fetcher.mock.calls[1]?.[1]?.headers).get('X-Product-Key')).toBe('app_alpha');
    expect(onMaintenance).toHaveBeenCalledWith(
      expect.objectContaining({ title: '维护中', content: '升级中' }),
      { productKey: 'app_alpha' },
    );
  });
});
