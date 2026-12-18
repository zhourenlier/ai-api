/**
 * 模块说明：管理端全局产品上下文 Pinia Store，管理可切换产品列表与当前选中的 X-Product-Key。
 */
import { computed, ref } from 'vue';
import { defineStore } from 'pinia';
import type { AdminClient, ProductOption } from '@project/api-client';

const PRODUCT_KEY_STORAGE = 'admin.current_product_key';

/** 安全读取本地持久化的当前产品标识。 */
function readStoredProductKey(): string {
  try {
    return globalThis.localStorage?.getItem(PRODUCT_KEY_STORAGE) ?? '';
  } catch {
    return '';
  }
}

/** 安全持久化当前产品标识到浏览器本地存储。 */
function writeStoredProductKey(value: string) {
  try {
    if (value) {
      globalThis.localStorage?.setItem(PRODUCT_KEY_STORAGE, value);
    } else {
      globalThis.localStorage?.removeItem(PRODUCT_KEY_STORAGE);
    }
  } catch {
    // 无痕或受限存储环境忽略写入失败，保持内存态正常工作。
  }
}

/** 管理端全局产品上下文 Store，驱动顶栏切换器与 API Client 的 X-Product-Key 自动注入。 */
export const useAdminProductStore = defineStore('admin-product', () => {
  const options = ref<ProductOption[]>([]);
  const currentProductKey = ref<string>(readStoredProductKey());
  const loading = ref(false);
  const loaded = ref(false);

  const currentProduct = computed(
    () => options.value.find((item) => item.productKey === currentProductKey.value) ?? null,
  );

  /** 拉取全部 ready 状态产品列表，并校验当前选中产品是否依然有效。 */
  async function loadOptions(api: AdminClient) {
    loading.value = true;
    try {
      const items = await api.listProductOptions();
      options.value = items;
      loaded.value = true;
      const stillValid = items.some((item) => item.productKey === currentProductKey.value);
      if (!stillValid) {
        const nextKey = items[0]?.productKey ?? '';
        currentProductKey.value = nextKey;
        writeStoredProductKey(nextKey);
      }
    } finally {
      loading.value = false;
    }
  }

  /** 切换当前操作的产品标识并持久化到本地存储。 */
  function selectProduct(productKey: string) {
    currentProductKey.value = productKey;
    writeStoredProductKey(productKey);
  }

  /** 清空产品上下文（如管理员退出登录时调用）。 */
  function reset() {
    options.value = [];
    currentProductKey.value = '';
    loaded.value = false;
    writeStoredProductKey('');
  }

  return {
    options,
    currentProductKey,
    currentProduct,
    loading,
    loaded,
    loadOptions,
    selectProduct,
    reset,
  };
});
