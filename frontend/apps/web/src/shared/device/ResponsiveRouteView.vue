<script setup lang="ts">
import type { WebRouteDefinition } from '../../router/routes';
import { useResponsiveView } from './useResponsiveView';
const props = defineProps<{ definition: WebRouteDefinition }>();
const activeView = useResponsiveView(() => props.definition);
</script>

<template>
  <component :is="activeView" />
</template>
