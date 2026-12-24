<script setup lang="ts">
import { computed, onMounted } from 'vue';
import PcPageLayout from '../../../layouts/pc/PcPageLayout.vue';
import pcBrandMark from '../../../assets/pc/brand-mark.svg';
import SlideCaptchaModal from '../../../shared/captcha/SlideCaptchaModal.vue';
import { useHealthStore } from '../shared/health';
import { SOURCE_EVENT_OPTIONS, useDevSandbox } from '../shared/sandbox';

const health = useHealthStore();
const sandbox = useDevSandbox();

onMounted(() => {
  void health.ensureLoaded();
});

const stateTitle = computed(() => {
  if (health.isLoading) return '正在连接用户服务';
  if (health.isReady) return '用户服务连接正常';
  if (health.status === 'error') return '暂时无法连接用户服务';
  return '等待健康检查';
});

const stateDescription = computed(() => {
  if (health.isReady) return `已连接到 ${health.service ?? '用户 API'}。`;
  if (health.status === 'error') return health.error?.message ?? '请稍后重试。';
  return '正在确认用户 API 是否可用。';
});

/** 手动触发健康检查刷新。 */
function retry(): void {
  void health.refresh({ force: true });
}
</script>

<template>
  <PcPageLayout eyebrow="DEV / TEST SANDBOX" title="多子产品联调工作台">
    <template #brand>
      <img :src="pcBrandMark" width="28" height="28" alt="" />
    </template>

    <section class="pc-home" aria-labelledby="health-title">
      <div class="pc-home__intro">
        <p>
          支持通过 URL <code>?product_key=xxx</code> 传入并缓存任意子产品标识（默认
          <code>test</code>），后续跨页面自动沿用；仅限本地开发与测试环境使用。
        </p>
      </div>

      <section class="pc-home__health" :data-state="health.status">
        <div>
          <p class="pc-home__status-label">服务状态</p>
          <h2 id="health-title">{{ stateTitle }}</h2>
          <p>{{ stateDescription }}</p>
          <p v-if="health.requestId" class="pc-home__request-id">请求 ID：{{ health.requestId }}</p>
        </div>
        <div class="pc-home__health-actions">
          <span v-if="health.isLoading" class="pc-home__loading" aria-live="polite">检查中</span>
          <button v-else type="button" class="pc-home__retry" @click="retry">重新检查</button>
        </div>
      </section>

      <section class="pc-home__context">
        <div>
          <p class="pc-home__status-label">当前联调请求头上下文</p>
          <p class="pc-home__mono">X-Product-Key: {{ sandbox.productStore.productKey }}</p>
          <p class="pc-home__mono">X-Device-Code: {{ sandbox.deviceCode }}</p>
          <p class="pc-home__mono">
            Token 状态：{{ sandbox.accessToken.value ? '已登录（按子产品独立缓存）' : '未登录' }}
          </p>
        </div>
        <button type="button" class="pc-home__secondary" @click="sandbox.refreshDeviceCode">
          重新生成设备码
        </button>
      </section>

      <div class="pc-home__grid">
        <section class="pc-home__card">
          <h3>子产品用户联调（{{ sandbox.productStore.productKey }}）</h3>
          <div class="pc-home__fields">
            <input v-model="sandbox.authForm.username" type="text" placeholder="用户名" />
            <input v-model="sandbox.authForm.password" type="password" placeholder="密码" />
            <input v-model="sandbox.authForm.nickname" type="text" placeholder="昵称（注册可选）" />
          </div>
          <div class="pc-home__actions">
            <button
              v-if="sandbox.authConfig.value.passwordRegisterEnabled"
              type="button"
              :disabled="sandbox.authLoading.value"
              @click="sandbox.submitRegister"
            >
              注册
            </button>
            <button
              type="button"
              :disabled="sandbox.authLoading.value"
              @click="sandbox.submitLogin"
            >
              登录
            </button>
            <button
              type="button"
              class="pc-home__secondary"
              :disabled="sandbox.authLoading.value"
              @click="sandbox.loadCurrentUser"
            >
              拉取 /users/me
            </button>
            <button
              v-if="sandbox.accessToken.value"
              type="button"
              class="pc-home__secondary"
              :disabled="sandbox.authLoading.value"
              @click="sandbox.refreshSession"
            >
              主动刷新 Token
            </button>
            <button
              v-if="sandbox.accessToken.value"
              type="button"
              class="pc-home__secondary"
              @click="sandbox.logout"
            >
              退出登录
            </button>
          </div>
          <div class="pc-home__fields">
            <input v-model="sandbox.phoneForm.phone" type="text" placeholder="手机号（短信登录）" />
            <select v-model="sandbox.phoneForm.scene" aria-label="短信场景">
              <option value="login">login（手机号登录）</option>
              <option value="bind">bind（绑定手机号）</option>
            </select>
            <input v-model="sandbox.phoneForm.code" type="text" placeholder="短信验证码" />
          </div>
          <div class="pc-home__actions">
            <button
              type="button"
              class="pc-home__secondary"
              :disabled="sandbox.authLoading.value"
              @click="sandbox.openSmsCaptcha"
            >
              发送短信验证码
            </button>
            <button
              type="button"
              :disabled="sandbox.authLoading.value"
              @click="sandbox.submitPhoneLogin"
            >
              手机号验证码登录
            </button>
          </div>
          <p v-if="sandbox.authFeedback.value" class="pc-home__ok">
            {{ sandbox.authFeedback.value }}
          </p>
          <p v-if="sandbox.authError.value" class="pc-home__err">{{ sandbox.authError.value }}</p>
          <pre v-if="sandbox.currentUser.value" class="pc-home__pre">{{
            JSON.stringify(sandbox.currentUser.value, null, 2)
          }}</pre>
        </section>

        <section class="pc-home__card">
          <h3>推广事件上报联调（{{ sandbox.productStore.productKey }}）</h3>
          <div class="pc-home__fields">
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
          <div class="pc-home__actions">
            <button
              type="button"
              :disabled="sandbox.eventLoading.value"
              @click="sandbox.submitEvent"
            >
              {{ sandbox.eventLoading.value ? '上报中...' : '发送事件上报' }}
            </button>
          </div>
          <p v-if="sandbox.eventError.value" class="pc-home__err">
            {{ sandbox.eventError.value }}
          </p>
          <pre v-if="sandbox.eventResult.value" class="pc-home__pre">{{
            JSON.stringify(sandbox.eventResult.value, null, 2)
          }}</pre>
        </section>
      </div>
    </section>
    <SlideCaptchaModal
      :open="sandbox.captchaModalOpen.value"
      @close="sandbox.captchaModalOpen.value = false"
      @verified="sandbox.submitSendSmsCode"
    />
  </PcPageLayout>
</template>

<style scoped src="../../../styles/pc/home.css"></style>
