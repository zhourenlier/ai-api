<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue';
import { ElMessage } from 'element-plus';
import type { MaintenanceNotice, MaintenanceStatus, ProductOption } from '@project/api-client';
import { useAdminApi } from '../../app/services';
import RequestErrorAlert from '../../shared/RequestErrorAlert.vue';
import { MAINTENANCE_STATUS } from '../../shared/status';
import { useAdminSessionStore } from '../auth/session';
import { useAdminProductStore } from '../product/product-store';

const api = useAdminApi();
const session = useAdminSessionStore();
const productStore = useAdminProductStore();

const items = ref<MaintenanceNotice[]>([]);
const productOptions = ref<ProductOption[]>([]);
const filterProductId = ref<number | undefined>(undefined);
const loading = ref(false);
const error = ref<unknown>(null);
const dialogVisible = ref(false);
const submitting = ref(false);

const form = reactive({
  productId: 0,
  title: '',
  content: '',
  status: MAINTENANCE_STATUS.DISABLED as MaintenanceStatus,
});

/** 根据产品 ID 查找展示名称。 */
function productName(productId: number): string {
  const found = productOptions.value.find((item) => item.id === productId);
  return found ? `${found.name} (${found.productKey})` : `产品 #${productId}`;
}

/** 加载单产品维护通知分页列表。 */
async function loadNotices() {
  loading.value = true;
  error.value = null;
  try {
    const result = await api.listMaintenanceNotices({
      page: 1,
      pageSize: 50,
      productId: filterProductId.value,
    });
    items.value = result.items;
  } catch (err) {
    error.value = err;
  } finally {
    loading.value = false;
  }
}

/** 提交新建单产品维护通知。 */
async function handleCreate() {
  submitting.value = true;
  error.value = null;
  try {
    await api.createMaintenanceNotice({
      productId: form.productId,
      title: form.title.trim(),
      content: form.content.trim(),
      status: form.status,
    });
    ElMessage.success('维护通知已创建');
    dialogVisible.value = false;
    form.title = '';
    form.content = '';
    form.status = MAINTENANCE_STATUS.DISABLED;
    await loadNotices();
  } catch (err) {
    error.value = err;
  } finally {
    submitting.value = false;
  }
}

/** 切换单条维护通知的开启/关闭状态（同产品仅允许开启 1 条）。 */
async function toggleNotice(item: MaintenanceNotice) {
  const nextStatus =
    item.status === MAINTENANCE_STATUS.ENABLED
      ? MAINTENANCE_STATUS.DISABLED
      : MAINTENANCE_STATUS.ENABLED;
  error.value = null;
  try {
    await api.updateMaintenanceNotice(item.id, {
      title: item.title,
      content: item.content,
      status: nextStatus,
      startAt: item.startAt ?? null,
      endAt: item.endAt ?? null,
    });
    ElMessage.success(
      nextStatus === MAINTENANCE_STATUS.ENABLED ? '已开启该产品维护模式' : '已关闭维护通知',
    );
    await loadNotices();
  } catch (err) {
    error.value = err;
  }
}

/** 删除已关闭的维护通知。 */
async function handleDelete(item: MaintenanceNotice) {
  error.value = null;
  try {
    await api.deleteMaintenanceNotice(item.id);
    ElMessage.success('维护通知已删除');
    await loadNotices();
  } catch (err) {
    error.value = err;
  }
}

onMounted(async () => {
  if (!productStore.loaded) {
    await productStore.loadOptions(api);
  }
  productOptions.value = productStore.options;
  if (productStore.currentProduct) {
    form.productId = productStore.currentProduct.id;
  }
  await loadNotices();
});
</script>

<template>
  <section class="page-panel">
    <div class="toolbar">
      <h2>产品维护通知</h2>
      <div class="actions">
        <el-select
          v-model="filterProductId"
          clearable
          placeholder="按产品筛选"
          style="width: 200px"
          @change="loadNotices"
        >
          <el-option
            v-for="prod in productOptions"
            :key="prod.id"
            :label="`${prod.name} (${prod.productKey})`"
            :value="prod.id"
          />
        </el-select>
        <el-button
          v-if="session.hasPermissions(['system.maintenance.create'])"
          type="primary"
          @click="dialogVisible = true"
        >
          新增维护通知
        </el-button>
      </div>
    </div>
    <RequestErrorAlert :error="error" />
    <el-table v-loading="loading" :data="items" border>
      <el-table-column prop="id" label="ID" width="70" />
      <el-table-column label="所属产品" min-width="160">
        <template #default="{ row }">{{ productName(row.productId) }}</template>
      </el-table-column>
      <el-table-column prop="title" label="标题" min-width="150" />
      <el-table-column prop="content" label="公告内容" min-width="220" show-overflow-tooltip />
      <el-table-column label="状态" width="100">
        <template #default="{ row }">
          <el-tag :type="row.status === MAINTENANCE_STATUS.ENABLED ? 'danger' : 'info'">
            {{ row.status === MAINTENANCE_STATUS.ENABLED ? '维护中' : '已关闭' }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column label="操作" width="180">
        <template #default="{ row }">
          <el-button
            v-if="session.hasPermissions(['system.maintenance.update'])"
            size="small"
            :type="row.status === MAINTENANCE_STATUS.ENABLED ? 'success' : 'warning'"
            @click="toggleNotice(row)"
          >
            {{ row.status === MAINTENANCE_STATUS.ENABLED ? '关闭' : '开启' }}
          </el-button>
          <el-button
            v-if="
              session.hasPermissions(['system.maintenance.delete']) &&
              row.status !== MAINTENANCE_STATUS.ENABLED
            "
            size="small"
            type="danger"
            @click="handleDelete(row)"
          >
            删除
          </el-button>
        </template>
      </el-table-column>
    </el-table>

    <el-dialog v-model="dialogVisible" title="新增单产品维护通知" width="500px">
      <el-form label-width="92px">
        <el-form-item label="目标产品">
          <el-select v-model="form.productId" placeholder="请选择产品" style="width: 100%">
            <el-option
              v-for="prod in productOptions"
              :key="prod.id"
              :label="`${prod.name} (${prod.productKey})`"
              :value="prod.id"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="维护标题">
          <el-input v-model="form.title" placeholder="例如：系统升级维护" />
        </el-form-item>
        <el-form-item label="公告内容">
          <el-input
            v-model="form.content"
            type="textarea"
            :rows="4"
            placeholder="返回给前端展示的维护提示"
          />
        </el-form-item>
        <el-form-item label="初始状态">
          <el-radio-group v-model="form.status">
            <el-radio :value="MAINTENANCE_STATUS.DISABLED">暂不开启</el-radio>
            <el-radio :value="MAINTENANCE_STATUS.ENABLED">立即开启</el-radio>
          </el-radio-group>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="submitting" @click="handleCreate">保存</el-button>
      </template>
    </el-dialog>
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
