<script setup lang="ts">
import { computed } from 'vue';
import { useAdminSessionStore } from '../auth/session';

const session = useAdminSessionStore();
const permissionCount = computed(() => session.permissions.length);
</script>

<template>
  <section class="dashboard">
    <div class="page-heading">
      <div>
        <p class="eyebrow">工作台</p>
        <h1>欢迎回来，{{ session.principal?.displayName ?? '管理员' }}</h1>
        <p>后台基础能力已就绪，菜单会根据当前账号权限动态显示。</p>
      </div>
    </div>
    <div class="summary-grid">
      <el-card shadow="never">
        <p class="metric-label">当前账号</p>
        <p class="metric-value">{{ session.principal?.username ?? '-' }}</p>
      </el-card>
      <el-card shadow="never">
        <p class="metric-label">有效权限</p>
        <p class="metric-value">{{ permissionCount }}</p>
      </el-card>
      <el-card shadow="never">
        <p class="metric-label">会话状态</p>
        <el-tag type="success">已认证</el-tag>
      </el-card>
    </div>
  </section>
</template>

<style scoped>
.page-heading {
  display: flex;
  justify-content: space-between;
  margin-bottom: 24px;
}

.eyebrow,
.metric-label {
  margin: 0 0 8px;
  color: #667085;
  font-size: 13px;
}

h1 {
  margin: 0;
  color: #172033;
  font-size: 24px;
}

.page-heading p:last-child {
  margin: 10px 0 0;
  color: #667085;
}

.summary-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 16px;
}

.metric-value {
  margin: 0;
  color: #172033;
  font-size: 22px;
  font-weight: 650;
}
</style>
