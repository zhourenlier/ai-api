<script setup lang="ts">
/**
 * 模块说明：管理后台列表页统一底部分页栏组件，统一分页器布局与右对齐样式。
 */
const props = withDefaults(
  defineProps<{
    /** 当前页码（从 1 开始）。 */
    page: number;
    /** 每页条数。 */
    pageSize?: number;
    /** 总条数。 */
    total: number;
  }>(),
  {
    pageSize: 20,
  },
);

const emit = defineEmits<{
  'update:page': [value: number];
  change: [page: number];
}>();

/** 同步页码并向上派发翻页事件。 */
function handleCurrentChange(nextPage: number): void {
  emit('update:page', nextPage);
  emit('change', nextPage);
}
</script>

<template>
  <div class="admin-pagination">
    <el-pagination
      :current-page="props.page"
      :page-size="props.pageSize"
      :total="props.total"
      layout="total, prev, pager, next"
      @current-change="handleCurrentChange"
    />
  </div>
</template>

<style scoped>
.admin-pagination {
  display: flex;
  justify-content: flex-end;
  margin-top: 16px;
}
</style>
