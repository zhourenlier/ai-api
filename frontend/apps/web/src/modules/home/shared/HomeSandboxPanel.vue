<script setup lang="ts">
/**
 * 模块说明：Web 联调沙盒首页共享交互面板，复用于 PC 与 Mobile 视图，保持双端原有样式类名与联调能力同步。
 */
import { computed } from 'vue';
import SlideCaptchaModal from '../../../shared/captcha/SlideCaptchaModal.vue';
import { SOURCE_EVENT_OPTIONS, useDevSandbox } from './sandbox';
import { useHealthStatusView } from './useHealthStatusView';

const props = defineProps<{
  /** 当前展示终端形态（决定沿用 pc-home 或 mobile-home 样式前缀与文案）。 */
  variant: 'pc' | 'mobile';
}>();

const prefix = computed(() => `${props.variant}-home`);
const { health, stateTitle, stateDescription, retry } = useHealthStatusView(props.variant);
const sandbox = useDevSandbox();
</script>

<template>
  <section :class="prefix" aria-labelledby="sandbox-health-title">
    <div v-if="variant === 'pc'" :class="`${prefix}__intro`">
      <p>
        支持通过 URL <code>?product_key=xxx</code> 传入并缓存任意子产品标识（默认
        <code>test</code>），后续跨页面自动沿用；仅限本地开发与测试环境使用。
      </p>
    </div>
    <p v-else :class="`${prefix}__intro`">
      URL 传入一次 <code>?product_key=xxx</code> 即自动缓存（默认 <code>test</code>），仅限 dev/test
      环境访问。
    </p>

    <section :class="`${prefix}__health`" :data-state="health.status">
      <div>
        <p :class="`${prefix}__status-label`">服务状态</p>
        <h2 id="sandbox-health-title">{{ stateTitle }}</h2>
        <p>{{ stateDescription }}</p>
        <p v-if="health.requestId" :class="`${prefix}__request-id`">
          请求 ID：{{ health.requestId }}
        </p>
      </div>
      <div :class="`${prefix}__health-actions`">
        <span v-if="health.isLoading" :class="`${prefix}__loading`" aria-live="polite">检查中</span>
        <button v-else type="button" :class="`${prefix}__retry`" @click="retry">重新检查</button>
      </div>
    </section>

    <section :class="variant === 'pc' ? `${prefix}__context` : `${prefix}__card`">
      <div>
        <p v-if="variant === 'pc'" :class="`${prefix}__status-label`">当前联调请求头上下文</p>
        <h3 v-else>请求头上下文</h3>
        <p :class="`${prefix}__mono`">X-Product-Key: {{ sandbox.productStore.productKey }}</p>
        <p :class="`${prefix}__mono`">X-Device-Code: {{ sandbox.deviceCode }}</p>
        <p :class="`${prefix}__mono`">
          Token 状态：{{ sandbox.accessToken.value ? '已登录（按子产品独立缓存）' : '未登录' }}
        </p>
      </div>
      <button type="button" :class="`${prefix}__secondary`" @click="sandbox.refreshDeviceCode">
        重新生成设备码
      </button>
    </section>

    <div :class="variant === 'pc' ? `${prefix}__grid` : undefined">
      <section :class="`${prefix}__card`">
        <h3>子产品用户联调（{{ sandbox.productStore.productKey }}）</h3>
        <div :class="`${prefix}__fields`">
          <input v-model="sandbox.authForm.username" type="text" placeholder="用户名" />
          <input v-model="sandbox.authForm.password" type="password" placeholder="密码" />
          <input v-model="sandbox.authForm.nickname" type="text" placeholder="昵称（注册可选）" />
        </div>
        <div :class="`${prefix}__actions`">
          <button
            v-if="sandbox.authConfig.value.passwordRegisterEnabled"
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
            :class="`${prefix}__secondary`"
            :disabled="sandbox.authLoading.value"
            @click="sandbox.loadCurrentUser"
          >
            拉取 /users/me
          </button>
          <button
            v-if="sandbox.accessToken.value"
            type="button"
            :class="`${prefix}__secondary`"
            :disabled="sandbox.authLoading.value"
            @click="sandbox.refreshSession"
          >
            主动刷新 Token
          </button>
          <button
            v-if="sandbox.accessToken.value"
            type="button"
            :class="`${prefix}__secondary`"
            @click="sandbox.logout"
          >
            退出登录
          </button>
        </div>
        <div :class="`${prefix}__fields`">
          <input v-model="sandbox.phoneForm.phone" type="text" placeholder="手机号（短信登录）" />
          <select v-model="sandbox.phoneForm.scene" aria-label="短信场景">
            <option value="login">login（手机号登录）</option>
            <option value="bind">bind（绑定手机号）</option>
          </select>
          <input v-model="sandbox.phoneForm.code" type="text" placeholder="短信验证码" />
        </div>
        <div :class="`${prefix}__actions`">
          <button
            type="button"
            :class="`${prefix}__secondary`"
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
        <p v-if="sandbox.authFeedback.value" :class="`${prefix}__ok`">
          {{ sandbox.authFeedback.value }}
        </p>
        <p v-if="sandbox.authError.value" :class="`${prefix}__err`">
          {{ sandbox.authError.value }}
        </p>
        <pre v-if="sandbox.currentUser.value" :class="`${prefix}__pre`">{{
          JSON.stringify(sandbox.currentUser.value, null, 2)
        }}</pre>
      </section>

      <section :class="`${prefix}__card`">
        <h3>推广事件上报联调（{{ sandbox.productStore.productKey }}）</h3>
        <div :class="`${prefix}__fields`">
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
        <div :class="`${prefix}__actions`">
          <button
            type="button"
            :class="variant === 'mobile' ? `${prefix}__submit` : undefined"
            :disabled="sandbox.eventLoading.value"
            @click="sandbox.submitEvent"
          >
            {{ sandbox.eventLoading.value ? '上报中...' : '发送事件上报' }}
          </button>
        </div>
        <p v-if="sandbox.eventError.value" :class="`${prefix}__err`">
          {{ sandbox.eventError.value }}
        </p>
        <pre v-if="sandbox.eventResult.value" :class="`${prefix}__pre`">{{
          JSON.stringify(sandbox.eventResult.value, null, 2)
        }}</pre>
      </section>
    </div>

    <SlideCaptchaModal
      :open="sandbox.captchaModalOpen.value"
      @close="sandbox.captchaModalOpen.value = false"
      @verified="sandbox.submitSendSmsCode"
    />
  </section>
</template>
