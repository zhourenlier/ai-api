<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue';
import { ElMessage } from 'element-plus';
import type { OAuthApp, ProductOAuthAppBindingInput } from '@project/api-client';
import { useAdminApi } from '../../app/services';
import RequestErrorAlert from '../../shared/RequestErrorAlert.vue';
import { useAdminSessionStore } from '../auth/session';
import { useAdminProductStore } from '../product/product-store';

interface SelectableRow {
  app: OAuthApp;
  selected: boolean;
  isDefault: boolean;
}

const api = useAdminApi();
const session = useAdminSessionStore();
const productStore = useAdminProductStore();

const loading = ref(false);
const saving = ref(false);
const error = ref<unknown>(null);
const rows = ref<SelectableRow[]>([]);

const canUpdate = computed(() => session.hasPermissions(['product.setting.update']));

/** 加载全部可用第三方应用选项与当前选中产品的已选用配置。 */
async function loadSetting() {
  if (!productStore.currentProductKey) {
    rows.value = [];
    return;
  }
  loading.value = true;
  error.value = null;
  try {
    const [options, setting] = await Promise.all([
      api.listOAuthAppOptions(),
      api.getProductOAuthSetting(),
    ]);
    const bindingMap = new Map(setting.items.map((item) => [item.oauthAppId, item]));
    rows.value = options.apps.map((app) => {
      const bound = bindingMap.get(app.id);
      return {
        app,
        selected: Boolean(bound && bound.enabled),
        isDefault: Boolean(bound && bound.isDefault),
      };
    });
  } catch (err) {
    error.value = err;
  } finally {
    loading.value = false;
  }
}

/** 将目标应用设为同平台同形态下的默认主应用，并自动取消同槽位其他应用的默认标记。 */
function markAsDefault(target: SelectableRow) {
  for (const row of rows.value) {
    if (row.app.provider === target.app.provider && row.app.appType === target.app.appType) {
      row.isDefault = row.app.id === target.app.id;
    }
  }
}

/** 切换应用勾选状态时同步维护同槽位默认标记。 */
function onToggleSelected(row: SelectableRow) {
  if (!row.selected) {
    row.isDefault = false;
    return;
  }
  const hasDefault = rows.value.some(
    (item) =>
      item.selected &&
      item.isDefault &&
      item.app.provider === row.app.provider &&
      item.app.appType === row.app.appType,
  );
  if (!hasDefault) {
    row.isDefault = true;
  }
}

/** 保存当前产品的第三方登录应用选用列表。 */
async function saveSetting() {
  saving.value = true;
  error.value = null;
  try {
    const items: ProductOAuthAppBindingInput[] = rows.value
      .filter((row) => row.selected)
      .map((row) => ({
        oauthAppId: row.app.id,
        isDefault: row.isDefault,
        enabled: true,
      }));
    await api.updateProductOAuthSetting({ items });
    ElMessage.success('产品第三方登录配置已保存');
    await loadSetting();
  } catch (err) {
    error.value = err;
  } finally {
    saving.value = false;
  }
}

watch(
  () => productStore.currentProductKey,
  () => {
    void loadSetting();
  },
);

onMounted(() => {
  void loadSetting();
});
</script>

<template>
  <section class="page-stack">
    <div class="page-header">
      <div>
        <h2>产品第三方登录配置</h2>
        <p class="muted">
          为当前产品勾选启用的第三方登录应用（支持同时启用微信 PC 扫码、公众号 H5
          及多个微信小程序并指定默认主应用；同平台多个有主体应用须归属同一开放平台主体）。
        </p>
      </div>
      <div class="toolbar-actions">
        <el-button :loading="loading" @click="loadSetting">刷新</el-button>
        <el-button v-if="canUpdate" type="primary" :loading="saving" @click="saveSetting">
          保存配置
        </el-button>
      </div>
    </div>

    <RequestErrorAlert :error="error" />

    <el-card shadow="never">
      <el-table :data="rows" :loading="loading" border stripe>
        <el-table-column label="启用" width="80" align="center">
          <template #default="{ row }">
            <el-checkbox
              v-model="row.selected"
              :disabled="!canUpdate"
              @change="onToggleSelected(row)"
            />
          </template>
        </el-table-column>
        <el-table-column label="平台" width="90">
          <template #default="{ row }">{{ row.app.providerLabel }}</template>
        </el-table-column>
        <el-table-column label="终端形态" width="130">
          <template #default="{ row }">{{ row.app.appTypeLabel }}</template>
        </el-table-column>
        <el-table-column label="应用名称" min-width="160">
          <template #default="{ row }">{{ row.app.name }}</template>
        </el-table-column>
        <el-table-column label="开放平台主体" min-width="150">
          <template #default="{ row }">{{ row.app.subjectName || '独立账号（无主体）' }}</template>
        </el-table-column>
        <el-table-column label="AppID" min-width="160">
          <template #default="{ row }">{{ row.app.appId }}</template>
        </el-table-column>
        <el-table-column label="同形态默认主应用" width="150" align="center">
          <template #default="{ row }">
            <el-tag v-if="row.selected && row.isDefault" type="success">默认主应用</el-tag>
            <el-button
              v-else-if="row.selected && canUpdate"
              link
              type="primary"
              @click="markAsDefault(row)"
            >
              设为默认
            </el-button>
            <span v-else class="muted">-</span>
          </template>
        </el-table-column>
      </el-table>
    </el-card>
  </section>
</template>

<style scoped>
.page-stack {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.page-header {
  display: flex;
  justify-content: space-between;
  align-items: flex-start;
  gap: 16px;
}

.toolbar-actions {
  display: flex;
  gap: 12px;
}

.muted {
  color: var(--el-text-color-secondary);
  margin: 4px 0 0;
  font-size: 13px;
}
</style>
