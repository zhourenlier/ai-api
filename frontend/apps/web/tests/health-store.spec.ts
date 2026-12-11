import { createPinia, setActivePinia } from 'pinia';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ApiError, type HealthResponse } from '../packages/api-client/src';
import { createHealthStore, type HealthClient } from '../src/modules/home/shared/health';

function healthy(requestId = 'health-request'): HealthResponse {
  return {
    code: 'OK',
    message: 'healthy',
    requestId,
    data: { service: 'api' },
  };
}

function deferred<T>() {
  let resolve!: (value: T | PromiseLike<T>) => void;
  let reject!: (reason?: unknown) => void;
  const promise = new Promise<T>((nextResolve, nextReject) => {
    resolve = nextResolve;
    reject = nextReject;
  });
  return { promise, resolve, reject };
}

beforeEach(() => {
  setActivePinia(createPinia());
});

describe('Web shared health state', () => {
  it('loads once, exposes the response requestId and preserves state for both views', async () => {
    const getHealth = vi.fn<HealthClient['getHealth']>().mockResolvedValue(healthy());
    const useStore = createHealthStore({ getHealth });

    const pcStore = useStore();
    await pcStore.ensureLoaded();
    const mobileStore = useStore();

    expect(mobileStore).toBe(pcStore);
    expect(pcStore.status).toBe('success');
    expect(pcStore.service).toBe('api');
    expect(pcStore.requestId).toBe('health-request');
    expect(getHealth).toHaveBeenCalledOnce();

    await mobileStore.ensureLoaded();
    await mobileStore.refresh();
    expect(getHealth).toHaveBeenCalledOnce();
  });

  it('deduplicates concurrent requests and forwards an AbortSignal', async () => {
    const pending = deferred<HealthResponse>();
    const getHealth = vi.fn<HealthClient['getHealth']>().mockReturnValue(pending.promise);
    const useStore = createHealthStore({ getHealth });
    const store = useStore();
    const controller = new AbortController();

    const first = store.refresh({ signal: controller.signal });
    const second = store.refresh();

    expect(store.status).toBe('loading');
    expect(store.isLoading).toBe(true);
    expect(getHealth).toHaveBeenCalledOnce();
    expect(getHealth).toHaveBeenCalledWith({ signal: controller.signal });

    pending.resolve(healthy('deduplicated-request'));
    await Promise.all([first, second]);
    expect(store.status).toBe('success');
    expect(store.requestId).toBe('deduplicated-request');
  });

  it('supports an explicit refresh after success', async () => {
    const getHealth = vi
      .fn<HealthClient['getHealth']>()
      .mockResolvedValueOnce(healthy('first-request'))
      .mockResolvedValueOnce(healthy('forced-request'));
    const store = createHealthStore({ getHealth })();

    await store.refresh();
    await store.refresh({ force: true });

    expect(getHealth).toHaveBeenCalledTimes(2);
    expect(store.requestId).toBe('forced-request');
  });

  it('keeps a typed API error and its requestId in retryable state', async () => {
    const apiError = new ApiError({
      message: 'user API unavailable',
      kind: 'server',
      httpStatus: 503,
      code: 'UNAVAILABLE',
      requestId: 'failed-request',
    });
    const getHealth = vi
      .fn<HealthClient['getHealth']>()
      .mockRejectedValueOnce(apiError)
      .mockResolvedValueOnce(healthy('retry-request'));
    const store = createHealthStore({ getHealth })();

    await store.ensureLoaded();
    expect(store.status).toBe('error');
    expect(store.error).toBe(apiError);
    expect(store.requestId).toBe('failed-request');

    await store.refresh();
    expect(store.status).toBe('success');
    expect(store.error).toBeNull();
    expect(store.requestId).toBe('retry-request');
  });

  it('normalizes unknown failures and resets all shared state', async () => {
    const getHealth = vi.fn<HealthClient['getHealth']>().mockRejectedValue(new Error('offline'));
    const store = createHealthStore({ getHealth })();

    await store.refresh();
    expect(store.error).toMatchObject({
      kind: 'network',
      httpStatus: 0,
      code: 'HEALTH_REQUEST_FAILED',
      message: 'offline',
    });

    store.reset();
    expect(store.status).toBe('idle');
    expect(store.response).toBeNull();
    expect(store.error).toBeNull();
    expect(store.requestId).toBeNull();
  });
});
