import { afterEach, describe, expect, it, vi } from 'vitest';
import {
  ApiError,
  WebErrorCode,
  createMemoryPlatform,
  createWebSdk,
} from '../packages/api-client/src';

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

describe('Portable Web SDK (@project/api-client)', () => {
  it('unwraps data, reports requestId via onResponse, and sends X-Request-ID', async () => {
    const fetcher = fetchMock().mockResolvedValue(
      jsonResponse({
        code: 'OK',
        message: 'healthy',
        requestId: 'server-health',
        data: { service: 'api' },
      }),
    );
    const onResponse = vi.fn();
    const sdk = createWebSdk({
      baseUrl: '  http://localhost:8000/// ',
      productKey: 'test',
      encryption: 'off',
      platform: createMemoryPlatform({
        fetcher,
        createRequestId: () => 'client-health',
      }),
      onResponse,
    });

    await expect(sdk.system.health()).resolves.toEqual({ service: 'api' });
    expect(onResponse).toHaveBeenCalledWith({
      path: '/api/v1/health',
      method: 'GET',
      requestId: 'server-health',
      productKey: undefined,
    });

    const [url, init] = fetcher.mock.calls[0]!;
    const headers = new Headers(init?.headers);
    expect(url).toBe('http://localhost:8000/api/v1/health');
    expect(headers.get('X-Request-ID')).toBe('client-health');
    expect(headers.get('Authorization')).toBeNull();
  });

  it('persists dual tokens on login, isolates sessions per product, and clears on logout', async () => {
    const fetcher = fetchMock()
      .mockResolvedValueOnce(
        jsonResponse({
          code: 'OK',
          message: 'logged in',
          requestId: 'req-login',
          data: {
            token: 'access-alpha',
            accessToken: 'access-alpha',
            accessExpiresAt: new Date(Date.now() + 3600_000).toISOString(),
            refreshToken: 'sid-1.secret-alpha',
            refreshExpiresAt: new Date(Date.now() + 86400_000).toISOString(),
            user: {
              id: 1,
              username: 'alice',
              nickname: 'Alice',
              avatar: '',
              status: 1,
              createdAt: '2026-12-22T00:00:00Z',
            },
          },
        }),
      )
      .mockResolvedValueOnce(
        jsonResponse({
          code: 'OK',
          message: 'logged out',
          requestId: 'req-logout',
          data: {},
        }),
      );

    const sdk = createWebSdk({
      baseUrl: 'http://localhost:8000',
      productKey: 'app_alpha',
      encryption: 'off',
      platform: createMemoryPlatform({ fetcher, deviceCode: 'dev-mem-1' }),
    });

    await sdk.auth.login({ username: 'alice', password: 'Password123!' });
    expect(sdk.session.isLoggedIn('app_alpha')).toBe(true);

    await sdk.switchProduct('app_beta');
    expect(sdk.session.isLoggedIn('app_beta')).toBe(false);

    await sdk.switchProduct('app_alpha');
    expect(sdk.session.isLoggedIn('app_alpha')).toBe(true);

    await sdk.auth.logout();
    expect(sdk.session.isLoggedIn('app_alpha')).toBe(false);
  });

  it('auto-refreshes once on 401 TOKEN_EXPIRED and replays the original request', async () => {
    const fetcher = fetchMock()
      .mockResolvedValueOnce(
        jsonResponse(
          { code: WebErrorCode.TOKEN_EXPIRED, message: 'expired', requestId: 'req-1', data: null },
          401,
        ),
      )
      .mockResolvedValueOnce(
        jsonResponse({
          code: 'OK',
          message: 'refreshed',
          requestId: 'req-refresh',
          data: {
            accessToken: 'access-new',
            accessExpiresAt: new Date(Date.now() + 3600_000).toISOString(),
            refreshToken: 'sid-1.secret-new',
            refreshExpiresAt: new Date(Date.now() + 86400_000).toISOString(),
          },
        }),
      )
      .mockResolvedValueOnce(
        jsonResponse({
          code: 'OK',
          message: 'loaded',
          requestId: 'req-me',
          data: {
            id: 1,
            username: 'alice',
            nickname: 'Alice',
            avatar: '',
            status: 1,
            createdAt: '2026-12-22T00:00:00Z',
          },
        }),
      );

    const sdk = createWebSdk({
      baseUrl: 'http://localhost:8000',
      productKey: 'test',
      encryption: 'off',
      platform: createMemoryPlatform({ fetcher, deviceCode: 'dev-mem-2' }),
    });
    await sdk.session.setSession({
      accessToken: 'access-old',
      accessExpiresAt: new Date(Date.now() + 3600_000).toISOString(),
      refreshToken: 'sid-1.secret-old',
    });

    const user = await sdk.user.me();
    expect(user.username).toBe('alice');
    expect(fetcher).toHaveBeenCalledTimes(3);
    const replayHeaders = new Headers(fetcher.mock.calls[2]![1]?.headers);
    expect(replayHeaders.get('Authorization')).toBe('Bearer access-new');
    expect(sdk.session.getCachedSession('test')?.refreshToken).toBe('sid-1.secret-new');
  });

  it('clears local session and notifies onSessionInvalid when kicked', async () => {
    const fetcher = fetchMock().mockResolvedValueOnce(
      jsonResponse(
        { code: WebErrorCode.TOKEN_KICKED, message: 'kicked', requestId: 'req-kick', data: null },
        401,
      ),
    );
    const onSessionInvalid = vi.fn();
    const sdk = createWebSdk({
      baseUrl: 'http://localhost:8000',
      productKey: 'test',
      encryption: 'off',
      platform: createMemoryPlatform({ fetcher }),
      onSessionInvalid,
    });
    await sdk.session.setSession({ accessToken: 'access-kicked', refreshToken: 'sid.secret' });

    await expect(sdk.user.me()).rejects.toBeInstanceOf(ApiError);
    expect(sdk.session.isLoggedIn('test')).toBe(false);
    expect(onSessionInvalid).toHaveBeenCalledWith('kicked', 'test', expect.any(ApiError));
  });

  it('notifies maintenance callback on 503 SERVICE_MAINTENANCE', async () => {
    const fetcher = fetchMock().mockResolvedValueOnce(
      jsonResponse(
        {
          code: WebErrorCode.SERVICE_MAINTENANCE,
          message: 'maintenance',
          requestId: 'req-503',
          data: { title: '系统升级', content: '预计 10 分钟' },
        },
        503,
      ),
    );
    const onMaintenance = vi.fn();
    const sdk = createWebSdk({
      baseUrl: 'http://localhost:8000',
      productKey: 'app_b',
      encryption: 'off',
      platform: createMemoryPlatform({ fetcher }),
      onMaintenance,
    });

    await expect(sdk.auth.getConfig()).rejects.toMatchObject({ httpStatus: 503 });
    expect(onMaintenance).toHaveBeenCalledWith(
      { title: '系统升级', content: '预计 10 分钟', startAt: null, endAt: null },
      { productKey: 'app_b' },
    );
  });

  it('isolates concurrent refreshes across different products without cross-contamination', async () => {
    const refreshResolvers: Record<string, (res: Response) => void> = {};
    const fetcher = fetchMock().mockImplementation((input, init) => {
      const url = String(input);
      const headers = new Headers(init?.headers);
      const prod = headers.get('X-Product-Key') || '';
      if (url.endsWith('/api/v1/users/token/refresh')) {
        return new Promise<Response>((resolve) => {
          refreshResolvers[prod] = resolve;
        });
      }
      if (headers.get('Authorization') === `Bearer old-${prod}`) {
        return Promise.resolve(
          jsonResponse(
            {
              code: WebErrorCode.TOKEN_EXPIRED,
              message: 'expired',
              requestId: `exp-${prod}`,
              data: null,
            },
            401,
          ),
        );
      }
      return Promise.resolve(
        jsonResponse({
          code: 'OK',
          message: 'ok',
          requestId: `me-${prod}`,
          data: {
            id: prod === 'app_a' ? 1 : 2,
            username: prod,
            nickname: prod,
            avatar: '',
            status: 1,
            createdAt: '2026-12-22T00:00:00Z',
          },
        }),
      );
    });

    const sdk = createWebSdk({
      baseUrl: 'http://localhost:8000',
      productKey: 'app_a',
      encryption: 'off',
      platform: createMemoryPlatform({ fetcher }),
    });
    const future = new Date(Date.now() + 3600_000).toISOString();
    await sdk.session.setSession(
      { accessToken: 'old-app_a', accessExpiresAt: future, refreshToken: 'rt-a' },
      'app_a',
    );
    await sdk.session.setSession(
      { accessToken: 'old-app_b', accessExpiresAt: future, refreshToken: 'rt-b' },
      'app_b',
    );

    const pA = sdk.user.me({ productKey: 'app_a' });
    const pB = sdk.user.me({ productKey: 'app_b' });

    await vi.waitFor(() => {
      expect(refreshResolvers.app_a).toBeDefined();
      expect(refreshResolvers.app_b).toBeDefined();
    });

    refreshResolvers.app_a!(
      jsonResponse({
        code: 'OK',
        message: 'ok',
        requestId: 'ref-a',
        data: {
          accessToken: 'new-app_a',
          accessExpiresAt: future,
          refreshToken: 'rt-a-2',
          refreshExpiresAt: future,
        },
      }),
    );
    refreshResolvers.app_b!(
      jsonResponse({
        code: 'OK',
        message: 'ok',
        requestId: 'ref-b',
        data: {
          accessToken: 'new-app_b',
          accessExpiresAt: future,
          refreshToken: 'rt-b-2',
          refreshExpiresAt: future,
        },
      }),
    );

    const [userA, userB] = await Promise.all([pA, pB]);
    expect(userA.username).toBe('app_a');
    expect(userB.username).toBe('app_b');
    expect(sdk.session.getCachedSession('app_a')?.accessToken).toBe('new-app_a');
    expect(sdk.session.getCachedSession('app_b')?.accessToken).toBe('new-app_b');
  });

  it('clears session on TOKEN_EXPIRED when no refreshToken exists and keeps session on 503 AUTH_STATE_UNAVAILABLE', async () => {
    const fetcher = fetchMock()
      .mockResolvedValueOnce(
        jsonResponse(
          {
            code: WebErrorCode.AUTH_STATE_UNAVAILABLE,
            message: 'unavailable',
            requestId: 'req-503-auth',
            data: null,
          },
          503,
        ),
      )
      .mockResolvedValueOnce(
        jsonResponse(
          {
            code: WebErrorCode.TOKEN_EXPIRED,
            message: 'expired',
            requestId: 'req-401-exp',
            data: null,
          },
          401,
        ),
      );
    const onSessionInvalid = vi.fn();
    const sdk = createWebSdk({
      baseUrl: 'http://localhost:8000',
      productKey: 'test',
      encryption: 'off',
      platform: createMemoryPlatform({ fetcher }),
      onSessionInvalid,
    });
    await sdk.session.setSession({ accessToken: 'access-only' });

    await expect(sdk.user.me()).rejects.toMatchObject({
      httpStatus: 503,
      code: WebErrorCode.AUTH_STATE_UNAVAILABLE,
    });
    expect(sdk.session.isLoggedIn('test')).toBe(true);
    expect(onSessionInvalid).not.toHaveBeenCalled();

    await expect(sdk.user.me()).rejects.toMatchObject({
      httpStatus: 401,
      code: WebErrorCode.TOKEN_EXPIRED,
    });
    expect(sdk.session.isLoggedIn('test')).toBe(false);
    expect(onSessionInvalid).toHaveBeenCalledWith('expired', 'test', expect.any(ApiError));
  });

  it('supports pure HttpClient without fetch/DOMException and exposes sdk.ready hydration', async () => {
    const store = new Map<string, string>([
      [
        'project_sdk_session:mini_app',
        JSON.stringify({ accessToken: 'hydrated-token', refreshToken: 'hydrated-rt' }),
      ],
    ]);
    const requests: Array<{ url: string; method: string; headers: Record<string, string> }> = [];
    const sdk = createWebSdk({
      baseUrl: 'https://api.example.com',
      productKey: 'mini_app',
      encryption: 'off',
      platform: {
        storage: {
          getItem: async (k) => store.get(k) ?? null,
          setItem: async (k, v) => {
            store.set(k, v);
          },
          removeItem: async (k) => {
            store.delete(k);
          },
        },
        lock: { withLock: (_name, task) => task() },
        device: {
          getDeviceCode: async () => 'uni-dev-01',
          regenerateDeviceCode: async () => 'uni-dev-02',
          getDeviceOs: async () => 'ios',
        },
        http: {
          request: async (req) => {
            requests.push({ url: req.url, method: req.method, headers: req.headers });
            return {
              status: 200,
              ok: true,
              json: async () => ({
                code: 'OK',
                message: 'cancelled',
                requestId: 'uni-req-1',
                data: {},
              }),
            };
          },
        },
        createRequestId: () => 'uni-client-1',
      },
    });

    await sdk.ready;
    expect(sdk.session.isLoggedIn('mini_app')).toBe(true);
    expect(sdk.session.getCachedSession('mini_app')?.accessToken).toBe('hydrated-token');

    await sdk.user.cancel({ password: 'Password123!' });
    expect(requests[0]).toMatchObject({
      url: 'https://api.example.com/api/v1/users/me/cancel',
      method: 'POST',
    });
    expect(requests[0]?.headers.Authorization).toBe('Bearer hydrated-token');
    expect(sdk.session.isLoggedIn('mini_app')).toBe(false);
  });

  it('transparently encrypts POST/GET requests and decrypts response data with WebCrypto', async () => {
    const keyPair = await globalThis.crypto.subtle.generateKey(
      {
        name: 'RSA-OAEP',
        modulusLength: 2048,
        publicExponent: new Uint8Array([1, 0, 1]),
        hash: 'SHA-256',
      },
      true,
      ['encrypt', 'decrypt'],
    );
    const spki = new Uint8Array(
      await globalThis.crypto.subtle.exportKey('spki', keyPair.publicKey),
    );
    const pemBody = Buffer.from(spki).toString('base64');
    const publicKeyPem = `-----BEGIN PUBLIC KEY-----\n${pemBody}\n-----END PUBLIC KEY-----`;

    const fetcher = fetchMock().mockImplementation(async (input, init) => {
      const url = String(input);
      if (url.endsWith('/api/v1/crypto/public-key')) {
        return jsonResponse({
          code: 'OK',
          message: 'loaded',
          requestId: 'req-pk',
          data: { mode: 'required', alg: 'RSA-OAEP-256+A256GCM', publicKey: publicKeyPem },
        });
      }
      const headers = new Headers(init?.headers);
      expect(headers.get('X-Encrypt')).toBe('v1');
      if ((init?.method ?? 'GET') === 'POST') {
        const env = JSON.parse(String(init?.body)) as { key: string; iv: string; data: string };
        const rawAes = new Uint8Array(
          await globalThis.crypto.subtle.decrypt(
            { name: 'RSA-OAEP' },
            keyPair.privateKey,
            Buffer.from(env.key, 'base64'),
          ),
        );
        const aesKey = await globalThis.crypto.subtle.importKey(
          'raw',
          rawAes,
          { name: 'AES-GCM' },
          false,
          ['encrypt', 'decrypt'],
        );
        const plainBuf = await globalThis.crypto.subtle.decrypt(
          { name: 'AES-GCM', iv: Buffer.from(env.iv, 'base64') },
          aesKey,
          Buffer.from(env.data, 'base64'),
        );
        const reqObj = JSON.parse(new TextDecoder().decode(plainBuf)) as {
          username: string;
          password: string;
        };
        expect(reqObj.username).toBe('alice');

        const respIv = globalThis.crypto.getRandomValues(new Uint8Array(12));
        const respPlain = new TextEncoder().encode(
          JSON.stringify({
            id: 99,
            username: 'alice',
            nickname: 'AliceEnc',
            avatar: '',
            status: 1,
            createdAt: '2026-12-23T00:00:00Z',
          }),
        );
        const respCt = new Uint8Array(
          await globalThis.crypto.subtle.encrypt(
            { name: 'AES-GCM', iv: respIv },
            aesKey,
            respPlain,
          ),
        );
        return jsonResponse({
          code: 'OK',
          message: 'registered',
          requestId: 'req-reg',
          data: {
            enc: 'v1',
            iv: Buffer.from(respIv).toString('base64'),
            ct: Buffer.from(respCt).toString('base64'),
          },
        });
      }
      const encKeyHeader = headers.get('X-Encrypt-Key');
      expect(encKeyHeader).toBeTruthy();
      const rawAes = new Uint8Array(
        await globalThis.crypto.subtle.decrypt(
          { name: 'RSA-OAEP' },
          keyPair.privateKey,
          Buffer.from(encKeyHeader!, 'base64'),
        ),
      );
      const aesKey = await globalThis.crypto.subtle.importKey(
        'raw',
        rawAes,
        { name: 'AES-GCM' },
        false,
        ['encrypt'],
      );
      const respIv = globalThis.crypto.getRandomValues(new Uint8Array(12));
      const respCt = new Uint8Array(
        await globalThis.crypto.subtle.encrypt(
          { name: 'AES-GCM', iv: respIv },
          aesKey,
          new TextEncoder().encode(
            JSON.stringify({ passwordRegisterEnabled: true, passwordLoginEnabled: true }),
          ),
        ),
      );
      return jsonResponse({
        code: 'OK',
        message: 'ok',
        requestId: 'req-cfg',
        data: {
          enc: 'v1',
          iv: Buffer.from(respIv).toString('base64'),
          ct: Buffer.from(respCt).toString('base64'),
        },
      });
    });

    const sdk = createWebSdk({
      baseUrl: 'http://localhost:8000',
      productKey: 'test',
      platform: createMemoryPlatform({ fetcher }),
    });

    const created = await sdk.auth.register({ username: 'alice', password: 'Password123!' });
    expect(created.id).toBe(99);
    expect(created.nickname).toBe('AliceEnc');

    const cfg = await sdk.auth.getConfig();
    expect(cfg.passwordRegisterEnabled).toBe(true);
    // 公钥只拉取一次并缓存：public-key + register + getConfig = 3 次请求
    expect(fetcher).toHaveBeenCalledTimes(3);
  });

  it('refreshes public key cache and retries once on 400 DECRYPT_FAILED', async () => {
    const generateKeyPair = async () => {
      const kp = await globalThis.crypto.subtle.generateKey(
        {
          name: 'RSA-OAEP',
          modulusLength: 2048,
          publicExponent: new Uint8Array([1, 0, 1]),
          hash: 'SHA-256',
        },
        true,
        ['encrypt', 'decrypt'],
      );
      const spki = new Uint8Array(await globalThis.crypto.subtle.exportKey('spki', kp.publicKey));
      const pem = `-----BEGIN PUBLIC KEY-----\n${Buffer.from(spki).toString('base64')}\n-----END PUBLIC KEY-----`;
      return { kp, pem };
    };
    const key1 = await generateKeyPair();
    const key2 = await generateKeyPair();
    let pkCalls = 0;

    const fetcher = fetchMock().mockImplementation(async (input, init) => {
      const url = String(input);
      if (url.endsWith('/api/v1/crypto/public-key')) {
        pkCalls += 1;
        return jsonResponse({
          code: 'OK',
          message: 'loaded',
          requestId: `req-pk-${pkCalls}`,
          data: {
            mode: 'required',
            alg: 'RSA-OAEP-256+A256GCM',
            publicKey: pkCalls === 1 ? key1.pem : key2.pem,
          },
        });
      }
      if (pkCalls === 1) {
        return jsonResponse(
          {
            code: WebErrorCode.DECRYPT_FAILED,
            message: 'decrypt failed',
            requestId: 'req-fail',
            data: null,
          },
          400,
        );
      }
      const headers = new Headers(init?.headers);
      const rawAes = new Uint8Array(
        await globalThis.crypto.subtle.decrypt(
          { name: 'RSA-OAEP' },
          key2.kp.privateKey,
          Buffer.from(headers.get('X-Encrypt-Key')!, 'base64'),
        ),
      );
      const aesKey = await globalThis.crypto.subtle.importKey(
        'raw',
        rawAes,
        { name: 'AES-GCM' },
        false,
        ['encrypt'],
      );
      const respIv = globalThis.crypto.getRandomValues(new Uint8Array(12));
      const respCt = new Uint8Array(
        await globalThis.crypto.subtle.encrypt(
          { name: 'AES-GCM', iv: respIv },
          aesKey,
          new TextEncoder().encode(
            JSON.stringify({ passwordRegisterEnabled: true, passwordLoginEnabled: true }),
          ),
        ),
      );
      return jsonResponse({
        code: 'OK',
        message: 'ok',
        requestId: 'req-retry-ok',
        data: {
          enc: 'v1',
          iv: Buffer.from(respIv).toString('base64'),
          ct: Buffer.from(respCt).toString('base64'),
        },
      });
    });

    const sdk = createWebSdk({
      baseUrl: 'http://localhost:8000',
      productKey: 'test',
      platform: createMemoryPlatform({ fetcher }),
    });

    const cfg = await sdk.auth.getConfig();
    expect(cfg.passwordLoginEnabled).toBe(true);
    expect(pkCalls).toBe(2);
  });

  it('exposes retryAfterSeconds and rate-limited kind on HTTP 429 responses', async () => {
    const futureDate = new Date(Date.now() + 20_000).toUTCString();
    const fetcher = fetchMock()
      .mockResolvedValueOnce(
        new Response(
          JSON.stringify({
            code: WebErrorCode.RATE_LIMITED,
            message: '请求过于频繁，请稍后重试',
            requestId: 'web-rl-sec',
            data: null,
          }),
          {
            status: 429,
            headers: { 'Content-Type': 'application/json', 'Retry-After': '8' },
          },
        ),
      )
      .mockResolvedValueOnce(
        new Response(
          JSON.stringify({
            code: WebErrorCode.QUOTA_EXCEEDED,
            message: '配额已用尽',
            requestId: 'web-rl-date',
            data: null,
          }),
          {
            status: 429,
            headers: { 'Content-Type': 'application/json', 'Retry-After': futureDate },
          },
        ),
      );
    const sdk = createWebSdk({
      baseUrl: 'http://localhost:8000',
      productKey: 'test',
      encryption: 'off',
      platform: createMemoryPlatform({ fetcher }),
    });

    await expect(sdk.auth.getConfig()).rejects.toMatchObject({
      httpStatus: 429,
      kind: 'rate-limited',
      code: WebErrorCode.RATE_LIMITED,
      isRateLimited: true,
      retryAfterSeconds: 8,
      requestId: 'web-rl-sec',
    });

    let dateErr: unknown;
    try {
      await sdk.auth.getConfig();
    } catch (err) {
      dateErr = err;
    }
    expect(dateErr).toBeInstanceOf(ApiError);
    const typed = dateErr as ApiError;
    expect(typed.kind).toBe('rate-limited');
    expect(typed.isRateLimited).toBe(true);
    expect(typed.retryAfterSeconds).toBeGreaterThanOrEqual(1);
    expect(typed.retryAfterSeconds).toBeLessThanOrEqual(25);
  });
});
