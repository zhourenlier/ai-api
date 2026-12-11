<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from 'vue';

let mediaQuery: MediaQueryList | undefined;
const supported = ref(readSupport());

function readSupport() {
  if (typeof globalThis.matchMedia === 'function') {
    return !globalThis.matchMedia('(max-width: 1023px)').matches;
  }
  return globalThis.innerWidth >= 1024;
}

function updateSupport(event?: MediaQueryListEvent) {
  const compact = event
    ? event.matches
    : mediaQuery
      ? mediaQuery.matches
      : globalThis.innerWidth < 1024;
  supported.value = !compact;
}

onMounted(() => {
  mediaQuery = globalThis.matchMedia('(max-width: 1023px)');
  updateSupport();
  mediaQuery.addEventListener('change', updateSupport);
});

onBeforeUnmount(() => mediaQuery?.removeEventListener('change', updateSupport));
</script>

<template>
  <slot v-if="supported" />
  <main v-else class="pc-only" aria-live="polite">
    <el-result
      icon="info"
      title="请在电脑上访问后台管理"
      sub-title="后台页面仅支持宽度不小于 1024px 的 PC 浏览器。"
    />
  </main>
</template>

<style scoped>
.pc-only {
  display: grid;
  min-height: 100vh;
  place-items: center;
  padding: 32px;
  background: #f4f7fb;
}
</style>
