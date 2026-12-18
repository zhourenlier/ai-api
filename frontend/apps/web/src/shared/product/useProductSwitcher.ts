/**
 * 模块说明：多子产品顶栏切换器组合式逻辑，供 PC 与 Mobile 布局共享，不含任何展示依赖。
 */
import { computed, ref } from 'vue';
import { useRouter } from 'vue-router';
import { resolveWebRuntimeMode } from '../../app/dev-gate';
import { DEFAULT_PRODUCT_KEY, getDefaultProductKey, useWebProductStore } from './product-context';

/** 提供当前子产品状态、最近切换历史与无刷新切换动作（兼容单测无 Router 场景）。 */
export function useProductSwitcher() {
  const productStore = useWebProductStore();
  let router: ReturnType<typeof useRouter> | undefined;
  try {
    router = useRouter();
  } catch {
    router = undefined;
  }

  const draftKey = ref('');
  const switchError = ref('');
  const runtimeMode = computed(() => resolveWebRuntimeMode());
  const defaultProductKey = computed(() => getDefaultProductKey());

  /** 提交切换至指定或输入的子产品，并写入浏览器持久化缓存。 */
  async function applySwitch(targetKey?: string): Promise<void> {
    const candidate = (targetKey ?? draftKey.value).trim();
    if (!candidate) {
      switchError.value = `请输入 product_key（如 ${DEFAULT_PRODUCT_KEY}）。`;
      return;
    }
    const result = await productStore.switchProduct(candidate, router);
    if (!result.ok) {
      switchError.value = result.error ?? '子产品切换失败';
      return;
    }
    switchError.value = '';
    draftKey.value = '';
  }

  /** 一键重置回默认子产品（test）。 */
  async function resetDefault(): Promise<void> {
    switchError.value = '';
    draftKey.value = '';
    await productStore.resetToDefault(router);
  }

  return {
    productStore,
    draftKey,
    switchError,
    runtimeMode,
    defaultProductKey,
    applySwitch,
    resetDefault,
  };
}
