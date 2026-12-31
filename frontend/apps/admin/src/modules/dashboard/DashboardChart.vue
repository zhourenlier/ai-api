<script setup lang="ts">
import { onMounted, onUnmounted, ref, watch } from 'vue';
import * as echarts from 'echarts/core';
import { BarChart, FunnelChart, LineChart } from 'echarts/charts';
import { GridComponent, LegendComponent, TooltipComponent } from 'echarts/components';
import { CanvasRenderer } from 'echarts/renderers';
import type { ECharts, EChartsCoreOption } from 'echarts/core';

echarts.use([
  LineChart,
  BarChart,
  FunnelChart,
  GridComponent,
  TooltipComponent,
  LegendComponent,
  CanvasRenderer,
]);

const props = withDefaults(defineProps<{ option: EChartsCoreOption; height?: string }>(), {
  height: '280px',
});

const containerRef = ref<HTMLElement | null>(null);
let instance: ECharts | null = null;

function handleResize() {
  instance?.resize();
}

onMounted(() => {
  if (!containerRef.value) return;
  instance = echarts.init(containerRef.value);
  instance.setOption(props.option, true);
  window.addEventListener('resize', handleResize);
});

watch(
  () => props.option,
  (nextOption) => {
    instance?.setOption(nextOption, true);
  },
  { deep: true },
);

onUnmounted(() => {
  window.removeEventListener('resize', handleResize);
  instance?.dispose();
  instance = null;
});
</script>

<template>
  <div ref="containerRef" class="dashboard-chart" :style="{ height }" />
</template>

<style scoped>
.dashboard-chart {
  width: 100%;
}
</style>
