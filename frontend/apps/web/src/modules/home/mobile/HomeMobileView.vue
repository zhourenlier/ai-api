<script setup lang="ts">
import { computed, onMounted } from 'vue';
import mobileBrandMark from '../../../assets/mobile/brand-mark.svg';
import MobilePageLayout from '../../../layouts/mobile/MobilePageLayout.vue';
import { useHealthStore } from '../shared/health';

const health = useHealthStore();

onMounted(() => {
  void health.ensureLoaded();
});

const stateTitle = computed(() => {
  if (health.isLoading) return '正在检查服务';
  if (health.isReady) return '服务可用';
  if (health.status === 'error') return '连接暂不可用';
  return '等待检查';
});

const stateDescription = computed(() => {
  if (health.isReady) return `已连接 ${health.service ?? '用户 API'}。`;
  if (health.status === 'error') return health.error?.message ?? '请稍后重试。';
  return '正在确认用户 API 是否可用。';
});

function retry(): void {
  void health.refresh({ force: true });
}
</script>

<template>
  <MobilePageLayout eyebrow="工作台" title="业务首页">
    <template #brand>
      <img :src="mobileBrandMark" width="24" height="24" alt="" />
    </template>

    <section class="mobile-home" aria-labelledby="mobile-health-title">
      <p class="mobile-home__intro">业务能力会同时提供 PC 和移动端页面。</p>

      <section class="mobile-home__health" :data-state="health.status">
        <p class="mobile-home__status-label">服务状态</p>
        <h2 id="mobile-health-title">{{ stateTitle }}</h2>
        <p>{{ stateDescription }}</p>
        <p v-if="health.requestId" class="mobile-home__request-id">
          请求 ID：{{ health.requestId }}
        </p>
        <button v-if="!health.isLoading" type="button" class="mobile-home__retry" @click="retry">
          重新检查
        </button>
        <span v-else class="mobile-home__loading" aria-live="polite">检查中</span>
      </section>
    </section>
  </MobilePageLayout>
</template>

<style scoped src="../../../styles/mobile/home.css"></style>
