import { createPinia, setActivePinia } from 'pinia';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ApiError, type HealthData } from '../packages/api-client/src';
import { createHealthStore, type HealthClient } from '../src/modules/home/shared/health';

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
  it('loads once, exposes requestId and preserves state for both views', async () => {
    const health = vi.fn<HealthClient['health']>().mockResolvedValue({ service: 'api' });
    const useStore = createHealthStore({ health }, () => 'health-request');

    const pcStore = useStore();
    await pcStore.ensureLoaded();
    const mobileStore = useStore();

    expect(mobileStore).toBe(pcStore);
    expect(pcStore.status).toBe('success');
    expect(pcStore.service).toBe('api');
    expect(pcStore.requestId).toBe('health-request');
    expect(health).toHaveBeenCalledOnce();

    await mobileStore.ensureLoaded();
    await mobileStore.refresh();
    expect(health).toHaveBeenCalledOnce();
  });

  it('deduplicates concurrent requests and forwards an AbortSignal', async () => {
    const pending = deferred<HealthData>();
    const health = vi.fn<HealthClient['health']>().mockReturnValue(pending.promise);
    const useStore = createHealthStore({ health }, () => 'deduplicated-request');
    const store = useStore();
    const controller = new AbortController();

    const first = store.refresh({ signal: controller.signal });
    const second = store.refresh();

    expect(store.status).toBe('loading');
    expect(store.isLoading).toBe(true);
    expect(health).toHaveBeenCalledOnce();
    expect(health).toHaveBeenCalledWith({ signal: controller.signal });

    pending.resolve({ service: 'api' });
    await Promise.all([first, second]);
    expect(store.status).toBe('success');
    expect(store.requestId).toBe('deduplicated-request');
  });

  it('supports an explicit refresh after success', async () => {
    let seq = 0;
    const health = vi
      .fn<HealthClient['health']>()
      .mockResolvedValueOnce({ service: 'api' })
      .mockResolvedValueOnce({ service: 'api' });
    const store = createHealthStore({ health }, () =>
      ++seq === 1 ? 'first-request' : 'forced-request',
    )();

    await store.refresh();
    await store.refresh({ force: true });

    expect(health).toHaveBeenCalledTimes(2);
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
    const health = vi
      .fn<HealthClient['health']>()
      .mockRejectedValueOnce(apiError)
      .mockResolvedValueOnce({ service: 'api' });
    const store = createHealthStore({ health }, () => 'retry-request')();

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
    const health = vi.fn<HealthClient['health']>().mockRejectedValue(new Error('offline'));
    const store = createHealthStore({ health }, () => null)();

    await store.refresh();
    expect(store.error).toMatchObject({
      kind: 'network',
      httpStatus: 0,
      code: 'HEALTH_REQUEST_FAILED',
      message: 'offline',
    });

    store.reset();
    expect(store.status).toBe('idle');
    expect(store.data).toBeNull();
    expect(store.error).toBeNull();
    expect(store.requestId).toBeNull();
  });
});
