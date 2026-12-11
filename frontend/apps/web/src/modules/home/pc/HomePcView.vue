<script setup lang="ts">
import { computed, onMounted } from 'vue';
import PcPageLayout from '../../../layouts/pc/PcPageLayout.vue';
import pcBrandMark from '../../../assets/pc/brand-mark.svg';
import { useHealthStore } from '../shared/health';

const health = useHealthStore();

onMounted(() => {
  void health.ensureLoaded();
});

const stateTitle = computed(() => {
  if (health.isLoading) return '正在连接用户服务';
  if (health.isReady) return '用户服务连接正常';
  if (health.status === 'error') return '暂时无法连接用户服务';
  return '等待健康检查';
});

const stateDescription = computed(() => {
  if (health.isReady) return `已连接到 ${health.service ?? '用户 API'}。`;
  if (health.status === 'error') return health.error?.message ?? '请稍后重试。';
  return '正在确认用户 API 是否可用。';
});

function retry(): void {
  void health.refresh({ force: true });
}
</script>

<template>
  <PcPageLayout eyebrow="系统概览" title="业务工作台">
    <template #brand>
      <img :src="pcBrandMark" width="28" height="28" alt="" />
    </template>

    <section class="pc-home" aria-labelledby="health-title">
      <div class="pc-home__intro">
        <p>业务页面将在此承载，PC 与移动端保持独立展示并共享业务状态。</p>
      </div>

      <section class="pc-home__health" :data-state="health.status">
        <div>
          <p class="pc-home__status-label">服务状态</p>
          <h2 id="health-title">{{ stateTitle }}</h2>
          <p>{{ stateDescription }}</p>
        </div>
        <div class="pc-home__health-actions">
          <span v-if="health.isLoading" class="pc-home__loading" aria-live="polite">检查中</span>
          <button v-else type="button" class="pc-home__retry" @click="retry">重新检查</button>
        </div>
      </section>

      <p v-if="health.requestId" class="pc-home__request-id">请求 ID：{{ health.requestId }}</p>
    </section>
  </PcPageLayout>
</template>

<style scoped src="../../../styles/pc/home.css"></style>
