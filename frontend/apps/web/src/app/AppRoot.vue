<script setup lang="ts">
import { computed, ref } from 'vue';
import { useRouter } from 'vue-router';
import { activeMaintenance, clearMaintenanceState } from './api';
import { isDevWebAllowed, resolveWebRuntimeMode } from './dev-gate';
import { DEFAULT_PRODUCT_KEY, switchActiveProductKey } from '../shared/product/product-context';

const router = useRouter();
const devAllowed = computed(() => isDevWebAllowed());
const runtimeMode = computed(() => resolveWebRuntimeMode());
const switchInput = ref('');
const switchError = ref('');

/** 在单产品 503 维护遮罩页直接切换到其他健康子产品。 */
async function handleSwitchFromMaintenance(targetKey?: string): Promise<void> {
  const next = (targetKey ?? switchInput.value).trim();
  const result = await switchActiveProductKey(next, router);
  if (!result.ok) {
    switchError.value = result.error ?? '切换失败';
    return;
  }
  switchError.value = '';
  switchInput.value = '';
  clearMaintenanceState();
}
</script>

<template>
  <section v-if="!devAllowed" class="dev-gate-overlay" role="alert">
    <div class="dev-gate-card">
      <p class="dev-gate-badge">DEV / TEST ONLY · 403</p>
      <h1>仅限本地开发与测试环境访问</h1>
      <p>
        当前 Web 应用仅作为多子产品本地开发与测试联调沙盒使用，已在当前环境（{{
          runtimeMode
        }}）禁用访问。
      </p>
      <p class="dev-gate-hint">
        本地调试请运行 <code>npm run dev</code>；测试环境部署请使用
        <code>npm run build:test</code> 或显式开启 <code>VITE_ENABLE_DEV_WEB=true</code>。
      </p>
    </div>
  </section>

  <section v-else-if="activeMaintenance" class="maintenance-overlay" role="alert">
    <div class="maintenance-card">
      <p class="maintenance-product">当前维护子产品：{{ activeMaintenance.productKey }}</p>
      <h1>{{ activeMaintenance.title }}</h1>
      <p>{{ activeMaintenance.content }}</p>
      <p v-if="activeMaintenance.endAt" class="maintenance-time">
        预计恢复时间：{{ activeMaintenance.endAt }}
      </p>
      <div class="maintenance-actions">
        <button type="button" class="maintenance-retry" @click="clearMaintenanceState">
          重新尝试访问
        </button>
        <button
          v-if="activeMaintenance.productKey !== DEFAULT_PRODUCT_KEY"
          type="button"
          class="maintenance-fallback"
          @click="handleSwitchFromMaintenance(DEFAULT_PRODUCT_KEY)"
        >
          切回默认产品（{{ DEFAULT_PRODUCT_KEY }}）
        </button>
      </div>
      <form class="maintenance-switch" @submit.prevent="handleSwitchFromMaintenance()">
        <input
          v-model="switchInput"
          type="text"
          placeholder="输入其他 product_key 切换"
          aria-label="切换其他子产品"
        />
        <button type="submit">切换</button>
      </form>
      <p v-if="switchError" class="maintenance-error">{{ switchError }}</p>
    </div>
  </section>

  <router-view v-else />
</template>

<style scoped>
.dev-gate-overlay,
.maintenance-overlay {
  display: grid;
  min-height: 100vh;
  place-items: center;
  padding: 24px;
  background: #f5f7fb;
}

.dev-gate-card,
.maintenance-card {
  max-width: 500px;
  width: 100%;
  padding: 32px;
  border-radius: 12px;
  background: #ffffff;
  box-shadow: 0 10px 30px rgba(15, 23, 42, 0.08);
  text-align: center;
}

.dev-gate-badge,
.maintenance-product {
  display: inline-block;
  margin: 0 0 12px;
  padding: 4px 10px;
  border-radius: 999px;
  background: #eff6ff;
  color: #1d4ed8;
  font-size: 12px;
  font-weight: 600;
}

.dev-gate-hint,
.maintenance-time {
  margin-top: 12px;
  color: #64748b;
  font-size: 13px;
  line-height: 1.6;
}

.maintenance-actions {
  display: flex;
  flex-wrap: wrap;
  justify-content: center;
  gap: 10px;
  margin-top: 20px;
}

.maintenance-retry,
.maintenance-fallback {
  padding: 10px 18px;
  border: 0;
  border-radius: 6px;
  cursor: pointer;
}

.maintenance-retry {
  background: #2563eb;
  color: #ffffff;
}

.maintenance-fallback {
  background: #e2e8f0;
  color: #0f172a;
}

.maintenance-switch {
  display: flex;
  gap: 8px;
  margin-top: 16px;
}

.maintenance-switch input {
  flex: 1;
  padding: 8px 10px;
  border: 1px solid #cbd5e1;
  border-radius: 6px;
}

.maintenance-switch button {
  padding: 8px 14px;
  border: 0;
  border-radius: 6px;
  background: #0f172a;
  color: #ffffff;
  cursor: pointer;
}

.maintenance-error {
  margin-top: 8px;
  color: #dc2626;
  font-size: 13px;
}
</style>
