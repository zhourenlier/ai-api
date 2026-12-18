/**
 * 模块说明：多子产品上下文与浏览器持久化缓存管理。
 * 解析优先级：URL ?product_key（兼容 ?productKey） → 浏览器 localStorage 缓存 → 默认 test。
 * 同时按 product_key 隔离客户端登录 JWT Token，确保无刷新切换子产品时零串扰。
 */
import { computed, ref } from 'vue';
import { defineStore } from 'pinia';
import type { LocationQuery, Router } from 'vue-router';

/** 默认兜底子产品标识。 */
export const DEFAULT_PRODUCT_KEY = 'test';
/** 当前激活子产品在浏览器 localStorage 中的持久化键名。 */
export const PRODUCT_KEY_STORAGE_KEY = 'project_web_product_key';
/** 最近切换过的子产品列表在浏览器 localStorage 中的缓存键名。 */
export const RECENT_PRODUCTS_STORAGE_KEY = 'project_web_recent_products';
/** 按子产品隔离的客户端 JWT Token 存储前缀。 */
export const PRODUCT_TOKEN_STORAGE_PREFIX = 'project_web_token:';

const PRODUCT_KEY_PATTERN = /^[a-z][a-z0-9_-]{1,31}$/;
const MAX_RECENT_PRODUCTS = 8;

type ProductSwitchListener = (nextKey: string, previousKey: string) => void;
const switchListeners = new Set<ProductSwitchListener>();

/** 校验产品标识是否符合后端 ResolveProduct 规范（小写字母开头，2~32 位字母/数字/下划线/连字符）。 */
export function isValidProductKey(raw: string): boolean {
  return PRODUCT_KEY_PATTERN.test(raw.trim());
}

/** 读取默认兜底子产品标识（支持合法的 VITE_DEFAULT_PRODUCT_KEY 覆盖，否则回退 test）。 */
export function getDefaultProductKey(
  envDefault = import.meta.env.VITE_DEFAULT_PRODUCT_KEY,
): string {
  const candidate = String(envDefault ?? '').trim();
  return isValidProductKey(candidate) ? candidate : DEFAULT_PRODUCT_KEY;
}

/** 从浏览器 localStorage 安全读取已缓存的子产品标识。 */
export function readCachedProductKey(): string | null {
  try {
    const cached = globalThis.localStorage?.getItem(PRODUCT_KEY_STORAGE_KEY)?.trim() ?? '';
    return isValidProductKey(cached) ? cached : null;
  } catch {
    return null;
  }
}

/** 将合法子产品标识持久化写入浏览器 localStorage，供后续不同页面直接使用。 */
export function writeCachedProductKey(productKey: string): void {
  const normalized = productKey.trim();
  if (!isValidProductKey(normalized)) {
    return;
  }
  try {
    globalThis.localStorage?.setItem(PRODUCT_KEY_STORAGE_KEY, normalized);
  } catch {
    // 隐私模式或无存储环境下仅保留内存状态
  }
}

/** 从浏览器 localStorage 读取最近使用过的子产品列表（始终包含默认产品）。 */
function readRecentProductKeys(defaultKey: string): string[] {
  const merged = new Set<string>([defaultKey]);
  let parsed: unknown = null;
  try {
    const raw = globalThis.localStorage?.getItem(RECENT_PRODUCTS_STORAGE_KEY);
    parsed = raw ? JSON.parse(raw) : null;
  } catch {
    return [defaultKey];
  }
  if (!Array.isArray(parsed)) {
    return [defaultKey];
  }
  for (const item of parsed) {
    if (typeof item === 'string' && isValidProductKey(item)) {
      merged.add(item.trim());
    }
  }
  return Array.from(merged).slice(0, MAX_RECENT_PRODUCTS);
}

/** 将最近切换过的子产品列表写回浏览器 localStorage。 */
function writeRecentProductKeys(keys: readonly string[]): void {
  try {
    globalThis.localStorage?.setItem(RECENT_PRODUCTS_STORAGE_KEY, JSON.stringify(keys));
  } catch {
    // 忽略不可写存储
  }
}

/** 从路由查询对象提取原始 product_key（优先 product_key，兼容 productKey）。 */
export function extractRawProductKeyFromQuery(
  query: LocationQuery | Record<string, unknown>,
): string | null {
  const candidate = query.product_key ?? query.productKey;
  if (Array.isArray(candidate)) {
    const first = candidate[0];
    return typeof first === 'string' ? first.trim() : null;
  }
  return typeof candidate === 'string' ? candidate.trim() : null;
}

/** 读取指定子产品在浏览器中独立保存的客户端 JWT Token。 */
export function getProductAccessToken(productKey: string): string {
  const normalized = productKey.trim();
  if (!normalized) {
    return '';
  }
  try {
    return globalThis.localStorage?.getItem(`${PRODUCT_TOKEN_STORAGE_PREFIX}${normalized}`) ?? '';
  } catch {
    return '';
  }
}

/** 保存或清除指定子产品的客户端 JWT Token。 */
export function setProductAccessToken(productKey: string, token: string): void {
  const normalized = productKey.trim();
  if (!normalized) {
    return;
  }
  const storageKey = `${PRODUCT_TOKEN_STORAGE_PREFIX}${normalized}`;
  try {
    if (token.trim()) {
      globalThis.localStorage?.setItem(storageKey, token.trim());
    } else {
      globalThis.localStorage?.removeItem(storageKey);
    }
  } catch {
    // 忽略不可写存储
  }
}

const activeProductKeyRef = ref<string>(readCachedProductKey() ?? getDefaultProductKey());
const invalidQueryKeyRef = ref<string | null>(null);
const recentProductKeysRef = ref<string[]>(
  readRecentProductKeys(activeProductKeyRef.value || getDefaultProductKey()),
);
const activeTokenRef = ref<string>(getProductAccessToken(activeProductKeyRef.value));

/** 记录最近使用过的产品标识并置顶（保留默认产品）。 */
function rememberRecentProductKey(productKey: string): void {
  const next = [
    productKey,
    ...recentProductKeysRef.value.filter((item) => item !== productKey),
  ].slice(0, MAX_RECENT_PRODUCTS);
  recentProductKeysRef.value = next;
  writeRecentProductKeys(next);
}

/** 注册子产品切换回调，供维护遮罩与联调沙盒实时响应切换事件。 */
export function onProductKeyChanged(listener: ProductSwitchListener): () => void {
  switchListeners.add(listener);
  return () => {
    switchListeners.delete(listener);
  };
}

/** 获取当前生效的子产品 X-Product-Key（供私有 API Client 动态调用）。 */
export function getActiveProductKey(): string {
  return activeProductKeyRef.value;
}

/** 获取当前激活子产品对应的客户端 JWT Token（供私有 API Client 动态调用）。 */
export function getActiveProductAccessToken(): string {
  return activeTokenRef.value;
}

/** 更新当前子产品的客户端 JWT Token 并同步持久化。 */
export function updateActiveProductAccessToken(token: string): void {
  const cleaned = token.trim();
  setProductAccessToken(activeProductKeyRef.value, cleaned);
  activeTokenRef.value = cleaned;
}

/** 内部统一应用新子产品标识、写入浏览器缓存并广播切换事件。 */
function applyActiveProductKey(nextKey: string, persistCache: boolean): boolean {
  const normalized = nextKey.trim();
  if (!isValidProductKey(normalized)) {
    return false;
  }
  const previous = activeProductKeyRef.value;
  invalidQueryKeyRef.value = null;
  activeProductKeyRef.value = normalized;
  if (persistCache) {
    writeCachedProductKey(normalized);
  }
  rememberRecentProductKey(normalized);
  activeTokenRef.value = getProductAccessToken(normalized);
  if (previous !== normalized) {
    for (const listener of switchListeners) {
      listener(normalized, previous);
    }
  }
  return true;
}

/** 根据路由 query 同步产品上下文：URL 一旦传入合法 product_key 即写入浏览器缓存；未传时直接复用缓存或默认 test。 */
export function syncProductKeyFromQuery(query: LocationQuery | Record<string, unknown>): string {
  const rawFromUrl = extractRawProductKeyFromQuery(query);
  if (rawFromUrl !== null && rawFromUrl !== '') {
    if (isValidProductKey(rawFromUrl)) {
      applyActiveProductKey(rawFromUrl, true);
      return activeProductKeyRef.value;
    }
    invalidQueryKeyRef.value = rawFromUrl;
    return activeProductKeyRef.value;
  }
  invalidQueryKeyRef.value = null;
  const cached = readCachedProductKey();
  const resolved = cached ?? getDefaultProductKey();
  applyActiveProductKey(resolved, false);
  return activeProductKeyRef.value;
}

/** 在测试或页面重置时从浏览器存储重新初始化产品上下文状态。 */
export function hydrateProductContextFromStorage(): string {
  invalidQueryKeyRef.value = null;
  const resolved = readCachedProductKey() ?? getDefaultProductKey();
  activeProductKeyRef.value = resolved;
  recentProductKeysRef.value = readRecentProductKeys(resolved);
  activeTokenRef.value = getProductAccessToken(resolved);
  return resolved;
}

/** 无刷新切换子产品：写入浏览器缓存，并在当前 URL 恰好携带旧 product_key 时同步更新 URL 参数。 */
export async function switchActiveProductKey(
  nextKey: string,
  router?: Router,
): Promise<{ ok: boolean; error?: string }> {
  const normalized = nextKey.trim();
  if (!isValidProductKey(normalized)) {
    return {
      ok: false,
      error:
        'product_key 格式非法：需以小写字母开头，长度 2~32 位，仅含小写字母/数字/下划线/连字符。',
    };
  }
  applyActiveProductKey(normalized, true);
  if (router) {
    const currentRoute = router.currentRoute.value;
    if ('product_key' in currentRoute.query || 'productKey' in currentRoute.query) {
      const nextQuery = { ...currentRoute.query };
      delete nextQuery.productKey;
      nextQuery.product_key = normalized;
      await router.replace({ query: nextQuery });
    }
  }
  return { ok: true };
}

/** 管理当前多子产品上下文的 Pinia Store，供 PC 与 Mobile 两端页面共享。 */
export const useWebProductStore = defineStore('web-product-context', () => {
  const productKey = computed(() => activeProductKeyRef.value);
  const invalidQueryKey = computed(() => invalidQueryKeyRef.value);
  const recentProductKeys = computed(() => recentProductKeysRef.value);
  const accessToken = computed(() => activeTokenRef.value);
  const isDefaultProduct = computed(() => activeProductKeyRef.value === getDefaultProductKey());

  /** 根据路由查询参数同步并缓存子产品标识。 */
  function syncFromRoute(query: LocationQuery | Record<string, unknown>): string {
    return syncProductKeyFromQuery(query);
  }

  /** 无刷新切换子产品并更新浏览器持久化缓存。 */
  function switchProduct(nextKey: string, router?: Router) {
    return switchActiveProductKey(nextKey, router);
  }

  /** 一键切回默认子产品（test）。 */
  function resetToDefault(router?: Router) {
    return switchActiveProductKey(getDefaultProductKey(), router);
  }

  /** 更新当前子产品的客户端登录 JWT Token。 */
  function setToken(token: string): void {
    updateActiveProductAccessToken(token);
  }

  /** 清除当前子产品的客户端登录 JWT Token。 */
  function clearToken(): void {
    updateActiveProductAccessToken('');
  }

  return {
    productKey,
    invalidQueryKey,
    recentProductKeys,
    accessToken,
    isDefaultProduct,
    syncFromRoute,
    switchProduct,
    resetToDefault,
    setToken,
    clearToken,
  };
});
