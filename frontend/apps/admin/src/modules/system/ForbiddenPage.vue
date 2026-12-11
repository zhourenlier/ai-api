<script setup lang="ts">
import { useRouter } from 'vue-router';

const router = useRouter();
</script>

<template>
  <section class="exception-page">
    <el-result icon="warning" title="无访问权限" sub-title="当前账号没有访问该页面所需的权限。">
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
