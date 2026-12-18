<script setup lang="ts">
import { computed, onMounted } from 'vue';
import mobileBrandMark from '../../../assets/mobile/brand-mark.svg';
import MobilePageLayout from '../../../layouts/mobile/MobilePageLayout.vue';
import { useHealthStore } from '../shared/health';
import { SOURCE_EVENT_OPTIONS, useDevSandbox } from '../shared/sandbox';

const health = useHealthStore();
const sandbox = useDevSandbox();

onMounted(() => {
  void health.ensureLoaded();
});

const stateTitle = computed(() => {
  if (health.isLoading) return '正在检查服务';
  if (health.isReady) return '服务可用';
  if (health.status === 'error') return '连接暂不可用';
  return '等待检查';
});

const stateDescription = computed(() => {
  if (health.isReady) return `已连接 ${health.service ?? '用户 API'}。`;
  if (health.status === 'error') return health.error?.message ?? '请稍后重试。';
  return '正在确认用户 API 是否可用。';
});

/** 手动触发健康检查刷新。 */
function retry(): void {
  void health.refresh({ force: true });
}
</script>

<template>
  <MobilePageLayout eyebrow="DEV / TEST SANDBOX" title="多子产品联调">
    <template #brand>
      <img :src="mobileBrandMark" width="24" height="24" alt="" />
    </template>

    <section class="mobile-home" aria-labelledby="mobile-health-title">
      <p class="mobile-home__intro">
        URL 传入一次 <code>?product_key=xxx</code> 即自动缓存（默认 <code>test</code>），仅限
        dev/test 环境访问。
      </p>

      <section class="mobile-home__health" :data-state="health.status">
        <p class="mobile-home__status-label">服务状态</p>
        <h2 id="mobile-health-title">{{ stateTitle }}</h2>
        <p>{{ stateDescription }}</p>
        <p v-if="health.requestId" class="mobile-home__request-id">
          请求 ID：{{ health.requestId }}
        </p>
        <button v-if="!health.isLoading" type="button" class="mobile-home__retry" @click="retry">
          重新检查
        </button>
        <span v-else class="mobile-home__loading" aria-live="polite">检查中</span>
      </section>

      <section class="mobile-home__card">
        <h3>请求头上下文</h3>
        <p class="mobile-home__mono">X-Product-Key: {{ sandbox.productStore.productKey }}</p>
        <p class="mobile-home__mono">X-Device-Code: {{ sandbox.deviceCode }}</p>
        <button type="button" class="mobile-home__secondary" @click="sandbox.refreshDeviceCode">
          重新生成设备码
        </button>
      </section>

      <section class="mobile-home__card">
        <h3>用户注册 / 登录（{{ sandbox.productStore.productKey }}）</h3>
        <div class="mobile-home__fields">
          <input v-model="sandbox.authForm.username" type="text" placeholder="用户名" />
          <input v-model="sandbox.authForm.password" type="password" placeholder="密码" />
          <input v-model="sandbox.authForm.nickname" type="text" placeholder="昵称（注册可选）" />
        </div>
        <div class="mobile-home__actions">
          <button
            type="button"
            :disabled="sandbox.authLoading.value"
            @click="sandbox.submitRegister"
          >
            注册
          </button>
          <button type="button" :disabled="sandbox.authLoading.value" @click="sandbox.submitLogin">
            登录
          </button>
          <button
            type="button"
            class="mobile-home__secondary"
            :disabled="sandbox.authLoading.value"
            @click="sandbox.loadCurrentUser"
          >
            /users/me
          </button>
        </div>
        <p v-if="sandbox.authFeedback.value" class="mobile-home__ok">
          {{ sandbox.authFeedback.value }}
        </p>
        <p v-if="sandbox.authError.value" class="mobile-home__err">
          {{ sandbox.authError.value }}
        </p>
        <pre v-if="sandbox.currentUser.value" class="mobile-home__pre">{{
          JSON.stringify(sandbox.currentUser.value, null, 2)
        }}</pre>
      </section>

      <section class="mobile-home__card">
        <h3>推广事件上报（{{ sandbox.productStore.productKey }}）</h3>
        <div class="mobile-home__fields">
          <input
            v-model="sandbox.eventForm.source"
            type="text"
            placeholder="渠道 source（默认 default）"
          />
          <select v-model.number="sandbox.eventForm.eventType" aria-label="事件类型">
            <option
              v-for="option in SOURCE_EVENT_OPTIONS"
              :key="option.value"
              :value="option.value"
            >
              {{ option.label }}
            </option>
          </select>
        </div>
        <button
          type="button"
          class="mobile-home__submit"
          :disabled="sandbox.eventLoading.value"
          @click="sandbox.submitEvent"
        >
          {{ sandbox.eventLoading.value ? '上报中...' : '发送事件上报' }}
        </button>
        <p v-if="sandbox.eventError.value" class="mobile-home__err">
          {{ sandbox.eventError.value }}
        </p>
        <pre v-if="sandbox.eventResult.value" class="mobile-home__pre">{{
          JSON.stringify(sandbox.eventResult.value, null, 2)
        }}</pre>
      </section>
    </section>
  </MobilePageLayout>
</template>

<style scoped src="../../../styles/mobile/home.css"></style>
