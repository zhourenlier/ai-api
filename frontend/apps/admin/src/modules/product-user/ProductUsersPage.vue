<script setup lang="ts">
import { onMounted, ref, watch } from 'vue';
import { ElMessage } from 'element-plus';
import type { ProductUser } from '@project/api-client';
import { useAdminApi } from '../../app/services';
import RequestErrorAlert from '../../shared/RequestErrorAlert.vue';
import {
  PRODUCT_USER_STATUS,
  formatProductUserStatus,
  productUserStatusTagType,
} from '../../shared/status';
import { useAdminSessionStore } from '../auth/session';
import { useAdminProductStore } from '../product/product-store';

const api = useAdminApi();
const session = useAdminSessionStore();
const productStore = useAdminProductStore();

const items = ref<ProductUser[]>([]);
const total = ref(0);
const usernameFilter = ref('');
const loading = ref(false);
const error = ref<unknown>(null);

/** 查询当前切换产品子库中的用户列表。 */
async function loadUsers() {
  if (!productStore.currentProductKey) {
    items.value = [];
    total.value = 0;
    return;
  }
  loading.value = true;
  error.value = null;
  try {
    const result = await api.listProductUsers({
      page: 1,
      pageSize: 20,
      username: usernameFilter.value.trim() || undefined,
    });
    items.value = result.items;
    total.value = result.total;
  } catch (err) {
    error.value = err;
  } finally {
    loading.value = false;
  }
}

/** 切换当前产品子库中指定用户的启用/停用状态。 */
async function toggleUserStatus(item: ProductUser) {
  const nextStatus =
    item.status === PRODUCT_USER_STATUS.ENABLED
      ? PRODUCT_USER_STATUS.DISABLED
      : PRODUCT_USER_STATUS.ENABLED;
  error.value = null;
  try {
    await api.updateProductUser(item.id, {
      nickname: item.nickname,
      status: nextStatus,
    });
    ElMessage.success(nextStatus === PRODUCT_USER_STATUS.ENABLED ? '用户已启用' : '用户已停用');
    await loadUsers();
  } catch (err) {
    error.value = err;
  }
}

watch(
  () => productStore.currentProductKey,
  () => {
    void loadUsers();
  },
);

onMounted(() => {
  void loadUsers();
});
</script>

<template>
  <section class="page-panel">
    <div class="toolbar">
      <h2>产品用户</h2>
      <div class="actions">
        <el-input
          v-model="usernameFilter"
          clearable
          placeholder="按用户名搜索"
          style="width: 220px"
          @keyup.enter="loadUsers"
        />
        <el-button type="primary" @click="loadUsers">查询</el-button>
      </div>
    </div>
    <el-alert
      v-if="!productStore.currentProductKey"
      type="warning"
      :closable="false"
      title="请先在顶部产品切换器中选择一个已就绪的产品，或前往“产品管理”创建产品。"
      style="margin-bottom: 16px"
    />
    <RequestErrorAlert :error="error" />
    <el-table v-loading="loading" :data="items" border>
      <el-table-column prop="id" label="ID" width="70" />
      <el-table-column prop="username" label="用户名" min-width="140" />
      <el-table-column prop="nickname" label="昵称" min-width="140" />
      <el-table-column prop="phone" label="手机号" min-width="140" />
      <el-table-column label="状态" width="100">
        <template #default="{ row }">
          <el-tag :type="productUserStatusTagType(row.status)">
            {{ formatProductUserStatus(row.status) }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column label="操作" width="120">
        <template #default="{ row }">
          <el-button
            v-if="session.hasPermissions(['product.user.update'])"
            size="small"
            @click="toggleUserStatus(row)"
          >
            {{ row.status === PRODUCT_USER_STATUS.ENABLED ? '停用' : '启用' }}
          </el-button>
        </template>
      </el-table-column>
    </el-table>
  </section>
</template>

<style scoped>
.toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 16px;
}

.actions {
  display: flex;
  gap: 8px;
}
</style>
