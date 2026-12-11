<script setup lang="ts">
import { computed } from 'vue';
import { isApiError } from '@project/api-client';

const props = withDefaults(
  defineProps<{
    compact?: boolean;
    error: unknown;
    fallback?: string;
  }>(),
  { compact: false, fallback: '操作失败，请稍后重试。' },
);

const message = computed(() =>
  props.error instanceof Error ? props.error.message : props.fallback,
);
const requestId = computed(() => (isApiError(props.error) ? props.error.requestId : ''));
</script>

<template>
  <el-alert :title="message" type="error" :closable="false" show-icon>
    <template v-if="requestId" #default>
      <span class="request-id">请求 ID：{{ requestId }}</span>
    </template>
  </el-alert>
</template>

<style scoped>
.request-id {
  color: #667085;
  font-size: 12px;
}
</style>
