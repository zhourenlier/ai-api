<script setup lang="ts">
import { onMounted, ref, watch } from 'vue';
import { ElMessage, ElMessageBox } from 'element-plus';
import type { Source } from '@project/api-client';
import { useAdminApi } from '../../app/services';
import RequestErrorAlert from '../../shared/RequestErrorAlert.vue';
import { useAdminSessionStore } from '../auth/session';
import { useAdminProductStore } from '../product/product-store';

const api = useAdminApi();
const session = useAdminSessionStore();
const productStore = useAdminProductStore();

const items = ref<Source[]>([]);
const total = ref(0);
const page = ref(1);
const keyword = ref('');
const loading = ref(false);
const error = ref<unknown>(null);

const dialogVisible = ref(false);
const newSourceName = ref('');
const submitting = ref(false);

/** 加载当前所选产品子库中的推广渠道分页列表。 */
async function loadSources() {
  if (!productStore.currentProductKey) {
    items.value = [];
    total.value = 0;
    return;
  }
  loading.value = true;
  error.value = null;
  try {
    const result = await api.listSources({
      page: page.value,
      pageSize: 20,
      keyword: keyword.value.trim() || undefined,
    });
    items.value = result.items;
    total.value = result.total;
  } catch (err) {
    error.value = err;
  } finally {
    loading.value = false;
  }
}

/** 打开新增推广渠道弹窗并重置输入。 */
function openCreateDialog() {
  newSourceName.value = '';
  dialogVisible.value = true;
}

/** 提交新增推广渠道至当前产品子库并刷新列表。 */
async function submitCreate() {
  const name = newSourceName.value.trim();
  if (!name) {
    ElMessage.warning('请输入渠道名称');
    return;
  }
  submitting.value = true;
  error.value = null;
  try {
    await api.createSource({ name });
    ElMessage.success('推广渠道已新增');
    dialogVisible.value = false;
    await loadSources();
  } catch (err) {
    error.value = err;
  } finally {
    submitting.value = false;
  }
}

/** 删除未被统计数据引用且非 default 的误建推广渠道。 */
async function handleDelete(item: Source) {
  try {
    await ElMessageBox.confirm(`确认删除推广渠道 "${item.name}" 吗？`, '删除确认', {
      type: 'warning',
    });
    await api.deleteSource(item.id);
    ElMessage.success('渠道已删除');
    await loadSources();
  } catch (err) {
    if (err !== 'cancel') {
      error.value = err;
    }
  }
}

watch(
  () => productStore.currentProductKey,
  () => {
    page.value = 1;
    void loadSources();
  },
);

onMounted(() => {
  void loadSources();
});
</script>

<template>
  <section class="page-panel">
    <div class="toolbar">
      <h2>推广渠道</h2>
      <div class="actions">
        <el-input
          v-model="keyword"
          clearable
          placeholder="按渠道名称搜索"
          style="width: 220px"
          @keyup.enter="loadSources"
        />
        <el-button type="primary" @click="loadSources">查询</el-button>
        <el-button
          v-if="session.hasPermissions(['product.source.create'])"
          type="success"
          :disabled="!productStore.currentProductKey"
          @click="openCreateDialog"
        >
          新增渠道
        </el-button>
      </div>
    </div>
    <el-alert
      v-if="!productStore.currentProductKey"
      type="warning"
      :closable="false"
      title="请先在顶部产品切换器中选择一个已就绪的产品。"
      style="margin-bottom: 16px"
    />
    <RequestErrorAlert :error="error" />
    <el-table v-loading="loading" :data="items" border>
      <el-table-column prop="id" label="ID" width="80" />
      <el-table-column label="渠道名称" min-width="200">
        <template #default="{ row }">
          <span>{{ row.name }}</span>
          <el-tag v-if="row.name === 'default'" size="small" type="info" style="margin-left: 8px">
            默认兜底
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column prop="createdAt" label="创建时间" min-width="200" />
      <el-table-column label="操作" width="120">
        <template #default="{ row }">
          <el-button
            v-if="session.hasPermissions(['product.source.delete']) && row.name !== 'default'"
            size="small"
            type="danger"
            plain
            @click="handleDelete(row)"
          >
            删除
          </el-button>
        </template>
      </el-table-column>
    </el-table>
    <el-dialog v-model="dialogVisible" title="新增推广渠道" width="420px">
      <el-form label-width="88px" @submit.prevent="submitCreate">
        <el-form-item label="渠道名称">
          <el-input
            v-model="newSourceName"
            placeholder="仅限字母、数字、下划线或短横线，最长 40 位"
            maxlength="40"
          />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="submitting" @click="submitCreate">确定</el-button>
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
