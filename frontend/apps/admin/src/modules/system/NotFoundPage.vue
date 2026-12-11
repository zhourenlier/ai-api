<script setup lang="ts">
import { useRouter } from 'vue-router';

const router = useRouter();
</script>

<template>
  <section class="exception-page">
    <el-result icon="error" title="页面不存在" sub-title="请从后台菜单中选择可访问的页面。">
      <template #extra
        ><el-button type="primary" @click="router.replace('/dashboard')"
          >返回工作台</el-button
        ></template
      >
    </el-result>
  </section>
</template>

<style scoped>
.exception-page {
  display: grid;
  min-height: 58vh;
  place-items: center;
}
</style>
