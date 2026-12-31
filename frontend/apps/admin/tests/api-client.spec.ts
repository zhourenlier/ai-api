import { afterEach, describe, expect, it, vi } from 'vitest';
import { ApiError, createAdminClient } from '../packages/api-client/src';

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

describe('Admin private API client', () => {
  it('parses a successful envelope and keeps login unauthenticated', async () => {
    const fetcher = fetchMock().mockResolvedValue(
      jsonResponse({
        code: 'OK',
        message: 'success',
        requestId: 'server-login',
        data: {
          accessToken: 'issued-token',
          admin: {
            id: 7,
            username: 'operator',
            displayName: 'Operator',
            permissions: ['system.admin.read'],
          },
        },
      }),
    );
    const client = createAdminClient({
      baseUrl: 'http://localhost:8001///',
      fetch: fetcher,
      getAccessToken: () => 'stale-token',
      createRequestId: () => 'client-login',
    });

    await expect(client.login({ username: 'operator', password: 'secret' })).resolves.toMatchObject(
      {
        accessToken: 'issued-token',
        admin: { id: 7, username: 'operator' },
      },
    );

    expect(fetcher).toHaveBeenCalledOnce();
    const [url, init] = fetcher.mock.calls[0]!;
    const headers = new Headers(init?.headers);
    expect(url).toBe('http://localhost:8001/admin/v1/auth/login');
    expect(init?.method).toBe('POST');
    expect(headers.get('X-Request-ID')).toBe('client-login');
    expect(headers.get('Authorization')).toBeNull();
    expect(JSON.parse(String(init?.body))).toEqual({
      username: 'operator',
      password: 'secret',
    });
  });

  it('adds Bearer and unwraps items for groups and permissions', async () => {
    const fetcher = fetchMock()
      .mockResolvedValueOnce(
        jsonResponse({
          code: 'OK',
          message: 'success',
          requestId: 'groups-request',
          data: {
            items: [
              {
                id: 3,
                name: 'Auditors',
                description: 'Read only',
                isRoot: false,
                permissionCodes: ['system.audit-log.read'],
                adminCount: 2,
                createdAt: '2026-08-24T00:00:00Z',
              },
            ],
          },
        }),
      )
      .mockResolvedValueOnce(
        jsonResponse({
          code: 'OK',
          message: 'success',
          requestId: 'permissions-request',
          data: {
            items: [
              {
                id: 11,
                code: 'system.audit-log.read',
                name: 'Read audit logs',
                module: 'audit',
              },
            ],
          },
        }),
      );
    const client = createAdminClient({
      baseUrl: 'http://localhost:8001',
      fetch: fetcher,
      getAccessToken: () => 'admin-token',
      createRequestId: () => 'client-request',
    });

    await expect(client.listAdminGroups()).resolves.toEqual([
      expect.objectContaining({ id: 3, name: 'Auditors' }),
    ]);
    await expect(client.listPermissions()).resolves.toEqual([
      expect.objectContaining({ code: 'system.audit-log.read' }),
    ]);

    for (const [, init] of fetcher.mock.calls) {
      const headers = new Headers(init?.headers);
      expect(headers.get('Authorization')).toBe('Bearer admin-token');
      expect(headers.get('X-Request-ID')).toBe('client-request');
    }
  });

  it('serializes typed list filters without empty query values', async () => {
    const fetcher = fetchMock().mockResolvedValue(
      jsonResponse({
        code: 'OK',
        message: 'success',
        requestId: 'admins-request',
        data: { items: [], total: 0, page: 2, pageSize: 50 },
      }),
    );
    const client = createAdminClient({
      baseUrl: 'http://localhost:8001',
      fetch: fetcher,
      createRequestId: () => 'client-request',
    });

    await client.listAdmins({ page: 2, pageSize: 50, status: 1, username: '' });

    expect(fetcher.mock.calls[0]?.[0]).toBe(
      'http://localhost:8001/admin/v1/admins?page=2&pageSize=50&status=1',
    );
  });

  it('uses the server error requestId and invalidates only protected 401 requests', async () => {
    const onUnauthorized = vi.fn();
    const fetcher = fetchMock()
      .mockResolvedValueOnce(
        jsonResponse(
          {
            code: 'UNAUTHORIZED',
            message: 'session expired',
            requestId: 'server-protected-401',
            data: null,
          },
          401,
        ),
      )
      .mockResolvedValueOnce(
        jsonResponse(
          {
            code: 'INVALID_CREDENTIALS',
            message: 'invalid credentials',
            requestId: 'server-login-401',
            data: null,
          },
          401,
        ),
      )
      .mockResolvedValueOnce(
        new Response('<html>expired</html>', {
          status: 401,
          headers: { 'Content-Type': 'text/html' },
        }),
      )
      .mockResolvedValueOnce(jsonResponse({ message: 'missing envelope fields' }, 401));
    const client = createAdminClient({
      baseUrl: 'http://localhost:8001',
      fetch: fetcher,
      onUnauthorized,
      createRequestId: () => 'client-fallback',
    });

    await expect(client.me()).rejects.toMatchObject({
      httpStatus: 401,
      code: 'UNAUTHORIZED',
      requestId: 'server-protected-401',
    });
    expect(onUnauthorized).toHaveBeenCalledOnce();

    await expect(
      client.login({ username: 'operator', password: 'wrong-password' }),
    ).rejects.toMatchObject({
      httpStatus: 401,
      code: 'INVALID_CREDENTIALS',
      requestId: 'server-login-401',
    });
    expect(onUnauthorized).toHaveBeenCalledOnce();

    await expect(client.me()).rejects.toMatchObject({
      httpStatus: 401,
      code: 'INVALID_RESPONSE',
    });
    await expect(client.me()).rejects.toMatchObject({
      httpStatus: 401,
      code: 'INVALID_ENVELOPE',
    });
    expect(onUnauthorized).toHaveBeenCalledTimes(3);
  });

  it.each([
    {
      name: 'forbidden envelope',
      response: jsonResponse(
        {
          code: 'FORBIDDEN',
          message: 'permission denied',
          requestId: 'server-403',
          data: null,
        },
        403,
      ),
      expected: { httpStatus: 403, code: 'FORBIDDEN', requestId: 'server-403' },
    },
    {
      name: 'server envelope',
      response: jsonResponse(
        {
          code: 'INTERNAL_ERROR',
          message: 'dependency failed',
          requestId: 'server-500',
          data: null,
        },
        500,
      ),
      expected: { httpStatus: 500, code: 'INTERNAL_ERROR', requestId: 'server-500' },
    },
    {
      name: 'invalid envelope',
      response: jsonResponse({ message: 'missing contract fields' }),
      expected: { httpStatus: 200, code: 'INVALID_ENVELOPE', requestId: 'client-error' },
    },
  ])('classifies $name', async ({ response, expected }) => {
    const client = createAdminClient({
      baseUrl: 'http://localhost:8001',
      fetch: fetchMock().mockResolvedValue(response),
      createRequestId: () => 'client-error',
    });

    await expect(client.me()).rejects.toMatchObject(expected);
  });

  it('classifies non-JSON, network and aborted requests', async () => {
    const nonJsonClient = createAdminClient({
      baseUrl: 'http://localhost:8001',
      fetch: fetchMock().mockResolvedValue(new Response('<html>failed</html>', { status: 502 })),
      createRequestId: () => 'non-json-request',
    });
    await expect(nonJsonClient.me()).rejects.toMatchObject({
      httpStatus: 502,
      code: 'INVALID_RESPONSE',
      requestId: 'non-json-request',
    });

    const networkClient = createAdminClient({
      baseUrl: 'http://localhost:8001',
      fetch: fetchMock().mockRejectedValue(new TypeError('offline')),
      createRequestId: () => 'network-request',
    });
    await expect(networkClient.me()).rejects.toMatchObject({
      httpStatus: 0,
      code: 'NETWORK_ERROR',
      requestId: 'network-request',
    });

    const abortError = Object.assign(new Error('aborted'), { name: 'AbortError' });
    const abortedClient = createAdminClient({
      baseUrl: 'http://localhost:8001',
      fetch: fetchMock().mockRejectedValue(abortError),
      createRequestId: () => 'aborted-request',
    });
    await expect(abortedClient.me()).rejects.toMatchObject({
      httpStatus: 0,
      code: 'REQUEST_ABORTED',
      requestId: 'aborted-request',
    });
  });

  it('exposes typed API errors', () => {
    const error = new ApiError({
      message: 'failed',
      httpStatus: 500,
      code: 'INTERNAL_ERROR',
      requestId: 'request-id',
    });

    expect(error).toBeInstanceOf(Error);
    expect(error.name).toBe('ApiError');
    expect(error.isRateLimited).toBe(false);
    expect(error.retryAfterSeconds).toBeNull();
  });

  it('parses HTTP 429 Retry-After seconds and HTTP-date headers', async () => {
    const futureDate = new Date(Date.now() + 15_000).toUTCString();
    const fetcher = fetchMock()
      .mockResolvedValueOnce(
        new Response(
          JSON.stringify({
            code: 'RATE_LIMITED',
            message: '请求过于频繁，请稍后重试',
            requestId: 'rl-sec',
            data: null,
          }),
          {
            status: 429,
            headers: { 'Content-Type': 'application/json', 'Retry-After': '12' },
          },
        ),
      )
      .mockResolvedValueOnce(
        new Response(
          JSON.stringify({
            code: 'QUOTA_EXCEEDED',
            message: '配额已用尽',
            requestId: 'rl-date',
            data: null,
          }),
          {
            status: 429,
            headers: { 'Content-Type': 'application/json', 'Retry-After': futureDate },
          },
        ),
      );
    const client = createAdminClient({
      baseUrl: 'http://localhost:8001',
      fetch: fetcher,
      createRequestId: () => 'client-rl',
    });

    await expect(client.me()).rejects.toMatchObject({
      httpStatus: 429,
      code: 'RATE_LIMITED',
      isRateLimited: true,
      retryAfterSeconds: 12,
      requestId: 'rl-sec',
    });

    let dateError: unknown;
    try {
      await client.me();
    } catch (err) {
      dateError = err;
    }
    expect(dateError).toBeInstanceOf(ApiError);
    const typed = dateError as ApiError;
    expect(typed.isRateLimited).toBe(true);
    expect(typed.retryAfterSeconds).toBeGreaterThanOrEqual(1);
    expect(typed.retryAfterSeconds).toBeLessThanOrEqual(20);
  });
});
