<script setup lang="ts">
import type { GroupReference } from '@project/api-client';
import { onMounted } from 'vue';
import RequestErrorAlert from '../../shared/RequestErrorAlert.vue';
import { formatDateTime } from '../../shared/format';
import { ADMIN_STATUS_OPTIONS, adminStatusTagType, formatAdminStatus } from '../../shared/status';
import { useAdminsPage } from './useAdminsPage';
const {
  admins,
  groups,
  loading,
  error,
  dialogVisible,
  saving,
  editing,
  page,
  pageSize,
  total,
  usernameFilter,
  statusFilter,
  formError,
  form,
  canCreate,
  canUpdate,
  canResetPassword,
  canDelete,
  load,
  openCreateDialog,
  openEditDialog,
  save,
  remove,
  resetPassword,
  resetTotp,
  unlock,
  search,
} = useAdminsPage();
onMounted(load);
</script>

<template>
  <section class="page">
    <div class="page-heading">
      <div>
        <p class="eyebrow">系统管理</p>
        <h1>管理员</h1>
      </div>
      <el-button v-if="canCreate" type="primary" @click="openCreateDialog">新增管理员</el-button>
    </div>

    <el-card shadow="never">
      <div class="toolbar">
        <el-input
          v-model="usernameFilter"
          clearable
          placeholder="按用户名筛选"
          @keyup.enter="search"
        />
        <el-select v-model="statusFilter" clearable placeholder="状态">
          <el-option
            v-for="option in ADMIN_STATUS_OPTIONS"
            :key="option.value"
            :label="option.label"
            :value="option.value"
          />
        </el-select>
        <el-button @click="search">查询</el-button>
      </div>
      <RequestErrorAlert v-if="error" :error="error" />
      <el-skeleton v-if="loading" :rows="6" animated />
      <el-empty v-else-if="!admins.length" description="暂无管理员数据" />
      <template v-else>
        <el-table :data="admins">
          <el-table-column prop="username" label="用户名" min-width="140" />
          <el-table-column prop="displayName" label="显示名称" min-width="140" />
          <el-table-column label="状态" width="100">
            <template #default="{ row }">
              <el-tag :type="adminStatusTagType(row.status)">
                {{ formatAdminStatus(row.status) }}
              </el-tag>
            </template>
          </el-table-column>
          <el-table-column label="安全状态" width="160">
            <template #default="{ row }">
              <div class="security-tags">
                <el-tag :type="row.totpEnabled ? 'success' : 'info'" size="small">
                  {{ row.totpEnabled ? '2FA 已开' : '2FA 未开' }}
                </el-tag>
                <el-tag v-if="row.locked" type="danger" size="small">已锁定</el-tag>
              </div>
            </template>
          </el-table-column>
          <el-table-column label="管理员组" min-width="200">
            <template #default="{ row }">{{
              row.groups.map((group: GroupReference) => group.name).join('、') || '-'
            }}</template>
          </el-table-column>
          <el-table-column label="创建时间" min-width="170">
            <template #default="{ row }">{{ formatDateTime(row.createdAt) }}</template>
          </el-table-column>
          <el-table-column label="操作" fixed="right" width="320">
            <template #default="{ row }">
              <el-tooltip v-if="row.isRoot" content="root 管理员受保护，不能修改、重置密码或删除。">
                <span><el-button link disabled>受保护</el-button></span>
              </el-tooltip>
              <template v-else>
                <el-button v-if="canUpdate" link type="primary" @click="openEditDialog(row)"
                  >编辑</el-button
                >
                <el-button v-if="canResetPassword" link type="primary" @click="resetPassword(row)">
                  重置密码
                </el-button>
                <el-button
                  v-if="canResetPassword && row.totpEnabled"
                  link
                  type="warning"
                  @click="resetTotp(row)"
                >
                  重置 2FA
                </el-button>
                <el-button
                  v-if="canResetPassword && row.locked"
                  link
                  type="warning"
                  @click="unlock(row)"
                >
                  解锁
                </el-button>
                <el-popconfirm
                  v-if="canDelete"
                  title="确认逻辑删除该管理员？"
                  @confirm="remove(row)"
                >
                  <template #reference><el-button link type="danger">删除</el-button></template>
                </el-popconfirm>
              </template>
            </template>
          </el-table-column>
        </el-table>
        <div class="pagination">
          <el-pagination
            v-model:current-page="page"
            :page-size="pageSize"
            :total="total"
            layout="total, prev, pager, next"
            @current-change="load"
          />
        </div>
      </template>
    </el-card>

    <el-dialog
      v-model="dialogVisible"
      :close-on-click-modal="false"
      :title="editing ? '编辑管理员' : '新增管理员'"
      width="560px"
    >
      <el-form label-position="top">
        <el-form-item label="用户名">
          <el-input v-model="form.username" :disabled="Boolean(editing)" autocomplete="off" />
        </el-form-item>
        <el-form-item label="显示名称"><el-input v-model="form.displayName" /></el-form-item>
        <el-form-item v-if="!editing" label="初始密码">
          <el-input
            v-model="form.password"
            type="password"
            show-password
            autocomplete="new-password"
          />
        </el-form-item>
        <el-form-item label="状态">
          <el-select v-model="form.status">
            <el-option
              v-for="option in ADMIN_STATUS_OPTIONS"
              :key="option.value"
              :label="option.label"
              :value="option.value"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="管理员组">
          <el-checkbox-group v-model="form.groupIds">
            <el-checkbox
              v-for="group in groups.filter((item) => !item.isRoot)"
              :key="group.id"
              :value="group.id"
            >
              {{ group.name }}
            </el-checkbox>
          </el-checkbox-group>
        </el-form-item>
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
.page-heading,
.toolbar,
.pagination {
  display: flex;
  align-items: center;
}

.page-heading {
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

.toolbar {
  gap: 10px;
  margin-bottom: 16px;
}

.toolbar :deep(.el-input) {
  width: 220px;
}

.toolbar :deep(.el-select) {
  width: 120px;
}

.pagination {
  justify-content: flex-end;
  margin-top: 16px;
}

.security-tags {
  display: inline-flex;
  flex-wrap: wrap;
  gap: 6px;
}
</style>
