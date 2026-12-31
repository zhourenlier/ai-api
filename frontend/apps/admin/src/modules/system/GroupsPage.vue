<script setup lang="ts">
import { onMounted } from 'vue';
import RequestErrorAlert from '../../shared/RequestErrorAlert.vue';
import { formatDateTime } from '../../shared/format';
import { useGroupsPage } from './useGroupsPage';
const {
  groups,
  permissions,
  productOptions,
  loading,
  loadingPermissions,
  error,
  formError,
  dialogVisible,
  saving,
  editing,
  form,
  canCreate,
  canUpdate,
  canDelete,
  canManagePermissions,
  load,
  openDialog,
  save,
  remove,
} = useGroupsPage();
onMounted(load);
</script>

<template>
  <section class="page">
    <div class="page-heading">
      <div>
        <p class="eyebrow">系统管理</p>
        <h1>管理员组与 API 权限</h1>
      </div>
      <el-button v-if="canCreate" type="primary" @click="openDialog()">新增管理员组</el-button>
    </div>
    <el-card shadow="never">
      <RequestErrorAlert v-if="error" :error="error" />
      <el-button v-if="error" class="retry" @click="load">重试加载</el-button>
      <el-skeleton v-if="loading" :rows="6" animated />
      <el-empty v-else-if="!groups.length" description="暂无管理员组数据" />
      <el-table v-else :data="groups">
        <el-table-column prop="name" label="名称" min-width="160" />
        <el-table-column prop="description" label="说明" min-width="220" show-overflow-tooltip />
        <el-table-column prop="adminCount" label="成员数" width="100" />
        <el-table-column label="权限数" width="100">
          <template #default="{ row }">{{ row.permissionCodes.length }}</template>
        </el-table-column>
        <el-table-column label="产品数据范围" width="150">
          <template #default="{ row }">
            <el-tag :type="row.allProducts !== false ? 'success' : 'primary'" size="small">
              {{
                row.allProducts !== false
                  ? '全部产品'
                  : `指定 ${(row.productIds ?? []).length} 个产品`
              }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="创建时间" min-width="170">
          <template #default="{ row }">{{ formatDateTime(row.createdAt) }}</template>
        </el-table-column>
        <el-table-column label="操作" fixed="right" width="160">
          <template #default="{ row }">
            <el-tooltip v-if="row.isRoot" content="root 管理员组受保护，不能编辑或删除。">
              <span><el-button link disabled>受保护</el-button></span>
            </el-tooltip>
            <template v-else>
              <el-button v-if="canUpdate" link type="primary" @click="openDialog(row)"
                >编辑权限</el-button
              >
              <el-popconfirm v-if="canDelete" title="确认删除该管理员组？" @confirm="remove(row)">
                <template #reference><el-button link type="danger">删除</el-button></template>
              </el-popconfirm>
            </template>
          </template>
        </el-table-column>
      </el-table>
    </el-card>

    <el-dialog
      v-model="dialogVisible"
      :close-on-click-modal="false"
      :title="editing ? '编辑管理员组' : '新增管理员组'"
      width="640px"
    >
      <el-form label-position="top">
        <el-form-item label="名称"><el-input v-model="form.name" /></el-form-item>
        <el-form-item label="说明"
          ><el-input v-model="form.description" type="textarea" :rows="3"
        /></el-form-item>
        <el-form-item label="API 权限">
          <el-skeleton v-if="loadingPermissions" :rows="3" animated />
          <el-checkbox-group v-else v-model="form.permissionCodes" class="permission-list">
            <el-checkbox
              v-for="permission in permissions"
              :key="permission.code"
              :value="permission.code"
            >
              {{ permission.module }} / {{ permission.name }}
            </el-checkbox>
          </el-checkbox-group>
        </el-form-item>
        <el-form-item label="产品数据范围">
          <el-radio-group v-model="form.allProducts">
            <el-radio :value="true">全部产品（含未来新建）</el-radio>
            <el-radio :value="false">指定产品集合</el-radio>
          </el-radio-group>
          <el-checkbox-group
            v-if="!form.allProducts"
            v-model="form.productIds"
            class="permission-list product-scope-list"
          >
            <el-checkbox v-for="item in productOptions" :key="item.id" :value="item.id">
              {{ item.name }} ({{ item.productKey }})
            </el-checkbox>
          </el-checkbox-group>
        </el-form-item>
        <el-alert
          v-if="!canManagePermissions"
          title="缺少权限目录读取权限，不能新增或编辑管理员组。"
          type="warning"
          :closable="false"
        />
        <el-alert v-if="formError" :title="formError" type="error" :closable="false" />
      </el-form>
      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="save">保存</el-button>
      </template>
    </el-dialog>
  </section>
</template>

<style scoped>
.page-heading {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 20px;
}

.eyebrow {
  margin: 0 0 6px;
  color: #667085;
  font-size: 13px;
}

h1 {
  margin: 0;
  color: #172033;
  font-size: 24px;
}

.permission-list {
  display: grid;
  width: 100%;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 12px;
}

.permission-list :deep(.el-checkbox) {
  margin-right: 0;
}

.retry {
  margin: 12px 0;
}

.product-scope-list {
  margin-top: 10px;
}
</style>
