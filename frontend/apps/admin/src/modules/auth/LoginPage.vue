<script setup lang="ts">
import { computed, ref } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { useAdminSessionStore } from './session';
import RequestErrorAlert from '../../shared/RequestErrorAlert.vue';

const route = useRoute();
const router = useRouter();
const session = useAdminSessionStore();
const username = ref('');
const password = ref('');
const totpCode = ref('');
const challengeToken = ref('');
const step = ref<'credentials' | 'totp'>('credentials');
const error = ref<unknown>(null);
const loading = ref(false);
const recoveryMessage = computed(() =>
  session.status === 'recovery-error' ? '上一次登录状态恢复失败，你可以重新登录。' : '',
);

function redirectTarget() {
  const value = route.query.redirect;
  return typeof value === 'string' && value.startsWith('/') && !value.startsWith('//')
    ? value
    : '/dashboard';
}

function resetToCredentials() {
  step.value = 'credentials';
  challengeToken.value = '';
  totpCode.value = '';
  error.value = null;
}

async function submit() {
  if (step.value === 'totp') {
    await submitTotp();
    return;
  }
  if (!username.value.trim() || !password.value) {
    error.value = new Error('请输入用户名和密码。');
    return;
  }
  loading.value = true;
  error.value = null;
  try {
    const outcome = await session.login({
      username: username.value.trim(),
      password: password.value,
    });
    if (outcome.requiresTotp) {
      if (!outcome.challengeToken) {
        throw new Error('二次验证会话初始化失败，请重新登录。');
      }
      challengeToken.value = outcome.challengeToken;
      totpCode.value = '';
      step.value = 'totp';
      return;
    }
    await router.replace(redirectTarget());
  } catch (cause) {
    error.value = cause;
  } finally {
    loading.value = false;
  }
}

async function submitTotp() {
  const code = totpCode.value.trim();
  if (!/^\d{6}$/.test(code)) {
    error.value = new Error('请输入 6 位数字动态验证码。');
    return;
  }
  loading.value = true;
  error.value = null;
  try {
    await session.loginTotp({ challengeToken: challengeToken.value, totpCode: code });
    await router.replace(redirectTarget());
  } catch (cause) {
    error.value = cause;
  } finally {
    loading.value = false;
  }
}
</script>

<template>
  <main class="login-page">
    <section class="login-panel" aria-labelledby="login-title">
      <div class="brand-mark">P</div>
      <p class="eyebrow">PROJECT ADMIN</p>
      <h1 id="login-title">后台管理登录</h1>
      <p class="description">使用管理员账号进入项目后台。</p>
      <el-alert v-if="recoveryMessage" :title="recoveryMessage" type="warning" :closable="false" />
      <form class="login-form" @submit.prevent="submit">
        <el-form v-if="step === 'credentials'" label-position="top">
          <el-form-item label="用户名">
            <el-input v-model="username" autocomplete="username" :disabled="loading" />
          </el-form-item>
          <el-form-item label="密码">
            <el-input
              v-model="password"
              autocomplete="current-password"
              type="password"
              show-password
              :disabled="loading"
            />
          </el-form-item>
          <RequestErrorAlert v-if="error" :error="error" />
          <el-button class="submit" type="primary" native-type="submit" :loading="loading">
            登录
          </el-button>
        </el-form>
        <el-form v-else label-position="top">
          <el-alert
            title="该账号已启用谷歌验证器二次验证（2FA），请输入 6 位动态码。"
            type="info"
            :closable="false"
            style="margin-bottom: 16px"
          />
          <el-form-item label="谷歌验证器动态码">
            <el-input
              v-model="totpCode"
              maxlength="6"
              inputmode="numeric"
              autocomplete="one-time-code"
              placeholder="请输入 6 位数字验证码"
              :disabled="loading"
            />
          </el-form-item>
          <RequestErrorAlert v-if="error" :error="error" />
          <el-button class="submit" type="primary" native-type="submit" :loading="loading">
            验证并登录
          </el-button>
          <el-button class="back-btn" text :disabled="loading" @click="resetToCredentials">
            返回重新输入账号密码
          </el-button>
        </el-form>
      </form>
    </section>
  </main>
</template>

<style scoped>
.login-page {
  display: grid;
  min-height: 100vh;
  place-items: center;
  padding: 48px;
  background: #e9f0fb;
}

.login-panel {
  width: min(420px, 100%);
  padding: 40px;
  border: 1px solid #dce5f2;
  border-radius: 8px;
  background: #ffffff;
  box-shadow: 0 20px 48px rgb(42 61 93 / 12%);
}

.brand-mark {
  display: grid;
  width: 36px;
  height: 36px;
  place-items: center;
  border-radius: 7px;
  background: #2d7ff9;
  color: #ffffff;
  font-weight: 700;
}

.eyebrow {
  margin: 24px 0 8px;
  color: #2d7ff9;
  font-size: 12px;
  font-weight: 700;
}

h1 {
  margin: 0;
  color: #172033;
  font-size: 24px;
}

.description {
  margin: 10px 0 24px;
  color: #667085;
}

.login-form {
  margin-top: 20px;
}

.submit {
  width: 100%;
  margin-top: 8px;
}

.back-btn {
  width: 100%;
  margin-top: 8px;
  margin-left: 0;
}
</style>
