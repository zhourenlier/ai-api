<script setup lang="ts">
import { onBeforeUnmount, onMounted, reactive, ref } from 'vue';
import { ElMessage } from 'element-plus';
import type { Product } from '@project/api-client';
import { useAdminApi } from '../../app/services';
import RequestErrorAlert from '../../shared/RequestErrorAlert.vue';
import { PRODUCT_STATUS, formatProductStatus, productStatusTagType } from '../../shared/status';
import { useAdminSessionStore } from '../auth/session';
import { useAdminProductStore } from './product-store';

const api = useAdminApi();
const session = useAdminSessionStore();
const productStore = useAdminProductStore();

const items = ref<Product[]>([]);
const total = ref(0);
const page = ref(1);
const pageSize = ref(20);
const loading = ref(false);
const error = ref<unknown>(null);
const createDialogVisible = ref(false);
const submitting = ref(false);

const createForm = reactive({
  productKey: '',
  name: '',
  description: '',
});

let pollTimer: ReturnType<typeof setInterval> | null = null;
let pollStartedAt = 0;

/** 判断产品是否允许手动重新建库（failed 或 pending 超过 5 分钟）。 */
function canReprovision(item: Product): boolean {
  if (item.status === PRODUCT_STATUS.FAILED) return true;
  if (item.status !== PRODUCT_STATUS.PENDING) return false;
  const refTime = new Date(item.lastRequestedAt ?? item.createdAt).getTime();
  return Date.now() - refTime >= 5 * 60 * 1000;
}

/** 将产品生命周期状态映射为中文展示文本。 */
function statusLabel(item: Product): string {
  if (item.status === PRODUCT_STATUS.FAILED) {
    return `失败（第 ${item.provisionAttempts} 次）`;
  }
  return formatProductStatus(item.status);
}

/** 停止建库状态轮询定时器。 */
function stopPolling() {
  if (pollTimer !== null) {
    clearInterval(pollTimer);
    pollTimer = null;
  }
}

/** 当列表中存在建库中产品时每 3 秒自动刷新，最长持续 2 分钟。 */
function syncPolling() {
  const hasInProgress = items.value.some(
    (item) => item.status === PRODUCT_STATUS.PENDING || item.status === PRODUCT_STATUS.PROVISIONING,
  );
  if (!hasInProgress) {
    stopPolling();
    return;
  }
  if (pollTimer !== null) return;
  pollStartedAt = Date.now();
  pollTimer = setInterval(() => {
    if (Date.now() - pollStartedAt >= 2 * 60 * 1000) {
      stopPolling();
      return;
    }
    void loadProducts(true);
  }, 3000);
}

/** 加载主库产品分页列表并同步刷新顶栏切换器选项。 */
async function loadProducts(silent = false) {
  if (!silent) loading.value = true;
  error.value = null;
  try {
    const result = await api.listProducts({ page: page.value, pageSize: pageSize.value });
    items.value = result.items;
    total.value = result.total;
    syncPolling();
  } catch (err) {
    error.value = err;
  } finally {
    loading.value = false;
  }
}

/** 提交新增产品并触发后端异步建库流程。 */
async function handleCreate() {
  submitting.value = true;
  error.value = null;
  try {
    await api.createProduct({
      productKey: createForm.productKey.trim(),
      name: createForm.name.trim(),
      description: createForm.description.trim(),
    });
    ElMessage.success('产品已创建，正在后台异步建库与迁移');
    createDialogVisible.value = false;
    createForm.productKey = '';
    createForm.name = '';
    createForm.description = '';
    await loadProducts();
  } catch (err) {
    error.value = err;
  } finally {
    submitting.value = false;
  }
}

/** 切换已就绪产品的启用/停用状态并刷新全局产品下拉选项。 */
async function toggleStatus(item: Product) {
  const nextStatus =
    item.status === PRODUCT_STATUS.READY ? PRODUCT_STATUS.DISABLED : PRODUCT_STATUS.READY;
  error.value = null;
  try {
    await api.updateProduct(item.id, {
      name: item.name,
      description: item.description,
      status: nextStatus,
    });
    ElMessage.success(nextStatus === PRODUCT_STATUS.READY ? '产品已启用' : '产品已停用');
    await Promise.all([loadProducts(), productStore.loadOptions(api)]);
  } catch (err) {
    error.value = err;
  }
}

/** 手动重新投递异步建库任务。 */
async function handleProvision(item: Product) {
  error.value = null;
  try {
    await api.provisionProduct(item.id);
    ElMessage.success('已重新投递异步建库任务');
    await loadProducts();
  } catch (err) {
    error.value = err;
  }
}

onMounted(() => {
  void loadProducts();
});

onBeforeUnmount(() => {
  stopPolling();
});
</script>

<template>
  <section class="page-panel">
    <div class="toolbar">
      <h2>产品管理</h2>
      <div class="actions">
        <el-button @click="loadProducts()">手动刷新</el-button>
        <el-button
          v-if="session.hasPermissions(['system.product.create'])"
          type="primary"
          @click="createDialogVisible = true"
        >
          新增产品
        </el-button>
      </div>
    </div>
    <RequestErrorAlert :error="error" />
    <el-table v-loading="loading" :data="items" border>
      <el-table-column prop="id" label="ID" width="70" />
      <el-table-column prop="productKey" label="产品标识" min-width="130" />
      <el-table-column prop="name" label="名称" min-width="140" />
      <el-table-column prop="dbName" label="数据库名" min-width="150" />
      <el-table-column label="数据库配置" width="110">
        <template #default="{ row }">
          <el-tag :type="row.dbSource === 'override' ? 'warning' : 'info'">
            {{ row.dbSource === 'override' ? '独立' : '公共' }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column label="状态" min-width="140">
        <template #default="{ row }">
          <el-tag :type="productStatusTagType(row.status)">
            {{ statusLabel(row) }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column
        prop="lastError"
        label="最近失败原因"
        min-width="180"
        show-overflow-tooltip
      />
      <el-table-column label="操作" width="210">
        <template #default="{ row }">
          <el-button
            v-if="session.hasPermissions(['system.product.provision']) && canReprovision(row)"
            size="small"
            type="warning"
            @click="handleProvision(row)"
          >
            重新建库
          </el-button>
          <el-button
            v-if="
              session.hasPermissions(['system.product.update']) &&
              (row.status === PRODUCT_STATUS.READY || row.status === PRODUCT_STATUS.DISABLED)
            "
            size="small"
            @click="toggleStatus(row)"
          >
            {{ row.status === PRODUCT_STATUS.READY ? '停用' : '启用' }}
          </el-button>
        </template>
      </el-table-column>
    </el-table>

    <el-dialog v-model="createDialogVisible" title="新增产品" width="480px">
      <el-alert
        type="info"
        :closable="false"
        title="如需使用独立数据库实例，请先在配置文件 data.product.overrides 中添加该产品标识并重启服务。"
        style="margin-bottom: 16px"
      />
      <el-form label-width="96px">
        <el-form-item label="产品标识">
          <el-input v-model="createForm.productKey" placeholder="小写字母开头，2~32位，如 app_a" />
        </el-form-item>
        <el-form-item label="产品名称">
          <el-input v-model="createForm.name" placeholder="请输入产品展示名称" />
        </el-form-item>
        <el-form-item label="产品描述">
          <el-input v-model="createForm.description" type="textarea" :rows="3" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="createDialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="submitting" @click="handleCreate">确定创建</el-button>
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
