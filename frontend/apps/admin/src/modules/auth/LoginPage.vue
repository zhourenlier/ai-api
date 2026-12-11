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

async function submit() {
  if (!username.value.trim() || !password.value) {
    error.value = new Error('请输入用户名和密码。');
    return;
  }
  loading.value = true;
  error.value = null;
  try {
    await session.login({ username: username.value.trim(), password: password.value });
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
        <el-form label-position="top">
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
</style>
