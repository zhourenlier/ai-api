<script setup lang="ts">
import { computed, inject, onMounted, ref } from 'vue';
import { Expand, Fold } from '@element-plus/icons-vue';
import { useRoute, useRouter } from 'vue-router';
import { ADMIN_API_KEY } from '../app/services';
import {
  ADMIN_ACCOUNT_ICON,
  ADMIN_NAVIGATION_GROUPS,
  visibleAdminNavigation,
} from '../navigation/admin-navigation';
import { useAdminSessionStore } from '../modules/auth/session';
import { useAdminProductStore } from '../modules/product/product-store';

defineProps<{ title: string }>();

const route = useRoute();
const router = useRouter();
const api = inject(ADMIN_API_KEY, null);
const session = useAdminSessionStore();
const productStore = useAdminProductStore();
const collapsed = ref(false);
const navigation = computed(() => visibleAdminNavigation(session.permissions));
const showPasswordExpiredBanner = computed(
  () => Boolean(session.principal?.passwordExpired) && route.path !== '/security',
);

onMounted(() => {
  if (api && !productStore.loaded && session.principal) {
    void productStore.loadOptions(api).catch(() => {
      // 顶栏产品列表加载失败不阻塞后台页面渲染，用户可在产品管理页重试。
    });
  }
});

function itemsFor(group: (typeof ADMIN_NAVIGATION_GROUPS)[number]) {
  return navigation.value.filter((item) => item.group === group);
}

async function selectMenu(path: string) {
  if (route.path !== path) await router.push(path);
}

async function handleAccount(command: string) {
  if (command === 'security') {
    if (route.path !== '/security') await router.push('/security');
    return;
  }
  if (command !== 'logout') return;
  try {
    await session.logout();
  } catch {
    // 登出请求失败也必须清理本地会话，避免保留已不可信的访问状态。
  }
  productStore.reset();
  await router.replace('/login');
}
</script>

<template>
  <el-container class="admin-shell">
    <el-aside class="sidebar" :width="collapsed ? '72px' : '244px'">
      <div class="brand" :class="{ compact: collapsed }">
        <span class="brand-mark">P</span>
        <span v-if="!collapsed">项目后台</span>
      </div>
      <nav class="nav" aria-label="后台菜单">
        <el-menu :collapse="collapsed" :default-active="route.path" @select="selectMenu">
          <template v-for="group in ADMIN_NAVIGATION_GROUPS" :key="group">
            <p v-if="!collapsed && itemsFor(group).length" class="nav-group">{{ group }}</p>
            <el-menu-item v-for="item in itemsFor(group)" :key="item.key" :index="item.path">
              <el-icon><component :is="item.icon" /></el-icon>
              <template #title>{{ item.title }}</template>
            </el-menu-item>
          </template>
        </el-menu>
      </nav>
      <div class="sidebar-footer">
        <el-tooltip :content="collapsed ? '展开侧栏' : '收起侧栏'" placement="right">
          <el-button circle text aria-label="切换侧栏" @click="collapsed = !collapsed">
            <el-icon><component :is="collapsed ? Expand : Fold" /></el-icon>
          </el-button>
        </el-tooltip>
      </div>
    </el-aside>
    <el-container class="workspace">
      <el-header class="topbar">
        <el-breadcrumb separator="/">
          <el-breadcrumb-item>后台管理</el-breadcrumb-item>
          <el-breadcrumb-item>{{ title }}</el-breadcrumb-item>
        </el-breadcrumb>
        <div class="topbar-right">
          <el-select
            v-if="productStore.options.length"
            :model-value="productStore.currentProductKey"
            size="small"
            placeholder="切换产品"
            style="width: 180px"
            @change="(value: string) => productStore.selectProduct(value)"
          >
            <el-option
              v-for="item in productStore.options"
              :key="item.productKey"
              :label="`${item.name} (${item.productKey})`"
              :value="item.productKey"
            />
          </el-select>
          <el-dropdown @command="handleAccount">
            <button class="account" type="button">
              <el-icon><component :is="ADMIN_ACCOUNT_ICON" /></el-icon>
              <span>{{ session.principal?.displayName ?? '管理员' }}</span>
            </button>
            <template #dropdown>
              <el-dropdown-menu>
                <el-dropdown-item command="security">账号安全</el-dropdown-item>
                <el-dropdown-item command="logout" divided>退出登录</el-dropdown-item>
              </el-dropdown-menu>
            </template>
          </el-dropdown>
        </div>
      </el-header>
      <el-main class="page-content">
        <el-alert
          v-if="showPasswordExpiredBanner"
          class="password-expired-banner"
          type="warning"
          :closable="false"
          show-icon
        >
          <template #title>
            <span>
              您的管理员密码已超过
              {{ session.principal?.passwordMaxAgeDays ?? 90 }} 天未更换（当前已使用
              {{ session.principal?.passwordAgeDays ?? 0 }} 天），建议尽快更新密码。
            </span>
            <el-button link type="primary" @click="selectMenu('/security')">前往账号安全</el-button>
          </template>
        </el-alert>
        <slot />
      </el-main>
    </el-container>
  </el-container>
</template>

<style scoped>
.admin-shell {
  min-height: 100vh;
}

.sidebar {
  position: relative;
  display: flex;
  flex-direction: column;
  overflow: hidden;
  background: #16243d;
  transition: width 180ms ease;
}

.brand {
  display: flex;
  align-items: center;
  gap: 10px;
  height: 64px;
  padding: 0 20px;
  overflow: hidden;
  color: #ffffff;
  font-size: 17px;
  font-weight: 650;
  white-space: nowrap;
}

.brand.compact {
  justify-content: center;
  padding: 0;
}

.brand-mark {
  display: grid;
  width: 28px;
  height: 28px;
  flex: 0 0 28px;
  place-items: center;
  border-radius: 6px;
  background: #2d7ff9;
  color: #ffffff;
  font-size: 14px;
}

.nav {
  flex: 1;
  overflow-y: auto;
}

.nav :deep(.el-menu) {
  border-right: 0;
  background: transparent;
}

.nav :deep(.el-menu-item) {
  margin: 2px 10px;
  border-radius: 5px;
  color: #b9c5d9;
}

.nav :deep(.el-menu-item:hover),
.nav :deep(.el-menu-item.is-active) {
  background: #253b60;
  color: #ffffff;
}

.nav :deep(.el-menu--collapse .el-menu-item) {
  margin: 2px 8px;
}

.nav-group {
  margin: 18px 20px 6px;
  color: #8190a8;
  font-size: 12px;
}

.sidebar-footer {
  display: flex;
  justify-content: flex-end;
  padding: 12px 16px;
  border-top: 1px solid #293d5e;
}

.sidebar-footer :deep(.el-button) {
  color: #b9c5d9;
}

.workspace {
  min-width: 0;
}

.topbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  height: 64px;
  padding: 0 28px;
  border-bottom: 1px solid #e7ecf3;
  background: #ffffff;
}

.topbar-right {
  display: inline-flex;
  align-items: center;
  gap: 16px;
}

.account {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  border: 0;
  background: transparent;
  color: #344054;
  cursor: pointer;
}

.page-content {
  min-width: 0;
  padding: 24px 28px 32px;
}

.password-expired-banner {
  margin-bottom: 16px;
}
</style>
