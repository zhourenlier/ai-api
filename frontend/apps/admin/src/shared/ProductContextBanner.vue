<script setup lang="ts">
/**
 * 模块说明：产品作用域页面顶部通用提示横幅，当未选择就绪产品时展示统一告警（支持页面自定义提示文案）。
 */
import { useAdminProductStore } from '../modules/product/product-store';

withDefaults(
  defineProps<{
    /** 告警提示文案，未传时使用通用文案。 */
    title?: string;
  }>(),
  {
    title: '请先在顶部产品切换器中选择一个已就绪的产品。',
  },
);

const productStore = useAdminProductStore();
</script>

<template>
  <el-alert
    v-if="!productStore.currentProductKey"
    type="warning"
    :closable="false"
    :title="title"
    style="margin-bottom: 16px"
  />
</template>
