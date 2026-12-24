// @vitest-environment jsdom
import { createPinia, setActivePinia } from 'pinia';
import { beforeEach, describe, expect, it } from 'vitest';
import { activeMaintenance, clearMaintenanceState, webSdk } from '../src/app/api';
import { isDevWebAllowed } from '../src/app/dev-gate';
import {
  DEFAULT_PRODUCT_KEY,
  PRODUCT_KEY_STORAGE_KEY,
  getActiveProductKey,
  hydrateProductContextFromStorage,
  syncProductKeyFromQuery,
  useWebProductStore,
} from '../src/shared/product/product-context';

function installMemoryLocalStorage(): Storage {
  const bucket = new Map<string, string>();
  const memoryStorage: Storage = {
    get length() {
      return bucket.size;
    },
    clear() {
      bucket.clear();
    },
    getItem(key: string) {
      return bucket.has(key) ? (bucket.get(key) ?? null) : null;
    },
    key(index: number) {
      return Array.from(bucket.keys())[index] ?? null;
    },
    removeItem(key: string) {
      bucket.delete(key);
    },
    setItem(key: string, value: string) {
      bucket.set(key, String(value));
    },
  };
  Object.defineProperty(globalThis, 'localStorage', {
    configurable: true,
    value: memoryStorage,
  });
  Object.defineProperty(window, 'localStorage', {
    configurable: true,
    value: memoryStorage,
  });
  return memoryStorage;
}

beforeEach(() => {
  installMemoryLocalStorage();
  setActivePinia(createPinia());
  hydrateProductContextFromStorage();
  clearMaintenanceState();
});

describe('Web dev-only access gate', () => {
  it('allows local dev and test environments while blocking default production builds', () => {
    expect(isDevWebAllowed({ DEV: true, MODE: 'development' })).toBe(true);
    expect(isDevWebAllowed({ DEV: false, MODE: 'test' })).toBe(true);
    expect(isDevWebAllowed({ DEV: false, MODE: 'production', VITE_APP_ENV: 'dev' })).toBe(true);
    expect(isDevWebAllowed({ DEV: false, MODE: 'production', VITE_ENABLE_DEV_WEB: 'true' })).toBe(
      true,
    );
    expect(isDevWebAllowed({ DEV: false, MODE: 'production' })).toBe(false);
  });
});

describe('Web multi-product URL caching and seamless switching', () => {
  it('defaults to test when no URL query or browser cache exists', () => {
    expect(syncProductKeyFromQuery({})).toBe(DEFAULT_PRODUCT_KEY);
    expect(getActiveProductKey()).toBe('test');
  });

  it('caches product_key once received from URL and reuses it across subsequent pages without query', () => {
    expect(syncProductKeyFromQuery({ product_key: 'app_alpha' })).toBe('app_alpha');
    expect(window.localStorage.getItem(PRODUCT_KEY_STORAGE_KEY)).toBe('app_alpha');

    expect(hydrateProductContextFromStorage()).toBe('app_alpha');
    expect(syncProductKeyFromQuery({})).toBe('app_alpha');
    expect(getActiveProductKey()).toBe('app_alpha');

    expect(syncProductKeyFromQuery({ productKey: 'app_beta' })).toBe('app_beta');
    expect(window.localStorage.getItem(PRODUCT_KEY_STORAGE_KEY)).toBe('app_beta');
  });

  it('rejects malformed URL product_key without corrupting active product or cache', () => {
    syncProductKeyFromQuery({ product_key: 'app_alpha' });
    const store = useWebProductStore();

    syncProductKeyFromQuery({ product_key: 'INVALID KEY!' });

    expect(store.productKey).toBe('app_alpha');
    expect(store.invalidQueryKey).toBe('INVALID KEY!');
    expect(window.localStorage.getItem(PRODUCT_KEY_STORAGE_KEY)).toBe('app_alpha');
  });

  it('isolates SDK sessions per product and clears previous maintenance state on switch', async () => {
    const store = useWebProductStore();
    await store.switchProduct('app_alpha');
    await webSdk.session.setSession({ accessToken: 'token-alpha' }, 'app_alpha');
    activeMaintenance.value = {
      productKey: 'app_alpha',
      title: '维护中',
      content: '正在升级',
    };

    await store.switchProduct('app_beta');
    expect(store.productKey).toBe('app_beta');
    expect((await webSdk.session.getSession('app_beta'))?.accessToken ?? '').toBe('');
    expect(activeMaintenance.value).toBeNull();

    await webSdk.session.setSession({ accessToken: 'token-beta' }, 'app_beta');
    await store.switchProduct('app_alpha');
    expect((await webSdk.session.getSession('app_alpha'))?.accessToken).toBe('token-alpha');

    await store.resetToDefault();
    expect(store.productKey).toBe('test');
  });
});
