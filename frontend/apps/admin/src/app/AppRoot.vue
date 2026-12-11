<script setup lang="ts">
import { computed } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { isApiError } from '@project/api-client';
import AdminLayout from '../layouts/AdminLayout.vue';
import PcOnlyGate from '../layouts/PcOnlyGate.vue';
import RequestErrorAlert from '../shared/RequestErrorAlert.vue';
import { useAdminSessionStore } from '../modules/auth/session';
import { resolveAdminRouteAccess } from '../router';

const route = useRoute();
const router = useRouter();
const session = useAdminSessionStore();
const isRecoveryError = computed(
  () => Boolean(route.meta.requiresAuth) && session.status === 'recovery-error',
);
const recoveryTitle = computed(() => {
  if (isApiError(session.recoveryError) && session.recoveryError.httpStatus >= 500) {
    return '服务暂时不可用';
  }
  return '无法恢复登录状态';
});

async function retryRecovery() {
  await session.retryRecovery();
  if (session.status !== 'authenticated') return;

  const redirect = resolveAdminRouteAccess(session, route.meta.requiredPermissions ?? []);
  if (redirect) await router.replace(redirect);
}
</script>

<template>
  <el-config-provider>
    <PcOnlyGate>
      <main v-if="isRecoveryError" class="recovery-state">
        <el-result icon="warning" :title="recoveryTitle" sub-title="请检查网络后重试。">
          <template #extra>
            <RequestErrorAlert
              v-if="session.recoveryError"
              :error="session.recoveryError"
              compact
            />
            <el-button type="primary" @click="retryRecovery">重试恢复</el-button>
          </template>
        </el-result>
      </main>
      <RouterView v-else v-slot="{ Component, route: activeRoute }">
        <component :is="Component" v-if="activeRoute.meta.public" />
        <AdminLayout v-else :title="String(activeRoute.meta.title ?? '后台管理')">
          <component :is="Component" />
        </AdminLayout>
      </RouterView>
    </PcOnlyGate>
  </el-config-provider>
</template>

<style scoped>
.recovery-state {
  display: grid;
  min-height: 100vh;
  place-items: center;
  padding: 32px;
}
</style>
