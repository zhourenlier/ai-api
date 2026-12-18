<script setup lang="ts">
import { activeMaintenance, clearMaintenanceState } from './api';
</script>

<template>
  <section v-if="activeMaintenance" class="maintenance-overlay" role="alert">
    <div class="maintenance-card">
      <h1>{{ activeMaintenance.title }}</h1>
      <p>{{ activeMaintenance.content }}</p>
      <p v-if="activeMaintenance.endAt" class="maintenance-time">
        预计恢复时间：{{ activeMaintenance.endAt }}
      </p>
      <button type="button" class="maintenance-retry" @click="clearMaintenanceState">
        重新尝试访问
      </button>
    </div>
  </section>
  <router-view v-else />
</template>

<style scoped>
.maintenance-overlay {
  display: grid;
  min-height: 100vh;
  place-items: center;
  padding: 24px;
  background: #f5f7fb;
}

.maintenance-card {
  max-width: 480px;
  width: 100%;
  padding: 32px;
  border-radius: 12px;
  background: #ffffff;
  box-shadow: 0 10px 30px rgba(15, 23, 42, 0.08);
  text-align: center;
}

.maintenance-time {
  margin-top: 12px;
  color: #64748b;
  font-size: 14px;
}

.maintenance-retry {
  margin-top: 20px;
  padding: 10px 20px;
  border: 0;
  border-radius: 6px;
  background: #2563eb;
  color: #ffffff;
  cursor: pointer;
}
</style>
