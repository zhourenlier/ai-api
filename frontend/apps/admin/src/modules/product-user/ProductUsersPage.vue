<script setup lang="ts">
import { useRouter } from 'vue-router';
import ProductContextBanner from '../../shared/ProductContextBanner.vue';
import RequestErrorAlert from '../../shared/RequestErrorAlert.vue';
import {
  PRODUCT_USER_STATUS,
  PRODUCT_USER_STATUS_OPTIONS,
  formatProductUserStatus,
  productUserStatusTagType,
} from '../../shared/status';
import {
  formatRegisterWay,
  formatRevokeReason,
  formatUserOperationType,
  useProductUsersPage,
} from './useProductUsersPage';

const router = useRouter();
const {
  session,
  productStore,
  items,
  total,
  page,
  pageSize,
  loading,
  error,
  filters,
  settingDialogVisible,
  settingLoading,
  settingForm,
  createDialogVisible,
  createSubmitting,
  createForm,
  editDialogVisible,
  editSubmitting,
  editForm,
  logsDrawerVisible,
  logsLoading,
  logsTargetUser,
  logsItems,
  logsHasMore,
  sessionsDrawerVisible,
  sessionsLoading,
  sessionsTargetUser,
  sessionsActiveOnly,
  sessionsItems,
  loadUsers,
  openSettingDialog,
  saveAuthSetting,
  openCreateDialog,
  submitCreateUser,
  openEditDialog,
  submitEditUser,
  handleResetPassword,
  handleCancelUser,
  openLogsDrawer,
  loadMoreLogs,
  openSessionsDrawer,
  loadSessions,
  revokeSessions,
} = useProductUsersPage();
</script>

<template>
  <section class="page-panel">
    <div class="toolbar">
      <h2>产品用户</h2>
      <div class="actions">
        <el-button
          v-if="session.hasPermissions(['product.setting.read'])"
          :disabled="!productStore.currentProductKey"
          @click="openSettingDialog"
        >
          注册与设备设置
        </el-button>
        <el-button
          v-if="session.hasPermissions(['product.user.create'])"
          type="primary"
          :disabled="!productStore.currentProductKey"
          @click="openCreateDialog"
        >
          新建用户
        </el-button>
      </div>
    </div>

    <div class="filter-bar">
      <el-input
        v-model="filters.id"
        clearable
        placeholder="用户ID"
        style="width: 110px"
        @keyup.enter="loadUsers(true)"
      />
      <el-input
        v-model="filters.username"
        clearable
        placeholder="用户名"
        style="width: 160px"
        @keyup.enter="loadUsers(true)"
      />
      <el-input
        v-model="filters.phone"
        clearable
        placeholder="手机号（精确）"
        style="width: 160px"
        @keyup.enter="loadUsers(true)"
      />
      <el-input
        v-model="filters.email"
        clearable
        placeholder="邮箱（精确）"
        style="width: 190px"
        @keyup.enter="loadUsers(true)"
      />
      <el-select
        v-model="filters.status"
        clearable
        placeholder="状态（默认不含已注销）"
        style="width: 190px"
      >
        <el-option
          v-for="opt in PRODUCT_USER_STATUS_OPTIONS"
          :key="opt.value"
          :label="opt.label"
          :value="opt.value"
        />
      </el-select>
      <el-button type="primary" @click="loadUsers(true)">查询</el-button>
    </div>

    <ProductContextBanner
      title="请先在顶部产品切换器中选择一个已就绪的产品，或前往“产品管理”创建产品。"
    />
    <RequestErrorAlert :error="error" />

    <el-table v-loading="loading" :data="items" border>
      <el-table-column prop="id" label="ID" width="75" />
      <el-table-column prop="username" label="用户名" min-width="130" />
      <el-table-column prop="nickname" label="昵称" min-width="120" />
      <el-table-column prop="phone" label="手机号" min-width="130" />
      <el-table-column prop="email" label="邮箱" min-width="160" />
      <el-table-column label="注册方式" width="100">
        <template #default="{ row }">{{ formatRegisterWay(row.registerWay) }}</template>
      </el-table-column>
      <el-table-column label="状态" width="90">
        <template #default="{ row }">
          <el-tag :type="productUserStatusTagType(row.status)">
            {{ formatProductUserStatus(row.status) }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column prop="lastLoginAt" label="最近登录" min-width="170" />
      <el-table-column label="操作" width="320" fixed="right">
        <template #default="{ row }">
          <div class="row-actions">
            <el-button
              v-if="
                row.status !== PRODUCT_USER_STATUS.CANCELLED &&
                session.hasPermissions(['product.user.update'])
              "
              size="small"
              @click="openEditDialog(row)"
            >
              编辑
            </el-button>
            <el-button
              v-if="
                row.status !== PRODUCT_USER_STATUS.CANCELLED &&
                session.hasPermissions(['product.user.reset-password'])
              "
              size="small"
              @click="handleResetPassword(row)"
            >
              重密
            </el-button>
            <el-button
              v-if="session.hasPermissions(['product.user-log.read'])"
              size="small"
              @click="openSessionsDrawer(row)"
            >
              设备
            </el-button>
            <el-button
              v-if="session.hasPermissions(['product.points.read'])"
              size="small"
              type="primary"
              plain
              @click="router.push({ path: '/points', query: { userId: String(row.id) } })"
            >
              积分
            </el-button>
            <el-button
              v-if="session.hasPermissions(['product.user-log.read'])"
              size="small"
              @click="openLogsDrawer(row)"
            >
              日志
            </el-button>
            <el-button
              v-if="
                row.status !== PRODUCT_USER_STATUS.CANCELLED &&
                session.hasPermissions(['product.user.cancel'])
              "
              size="small"
              type="danger"
              plain
              @click="handleCancelUser(row)"
            >
              注销
            </el-button>
          </div>
        </template>
      </el-table-column>
    </el-table>

    <div class="pager">
      <el-pagination
        v-model:current-page="page"
        v-model:page-size="pageSize"
        layout="total, prev, pager, next"
        :total="total"
        @current-change="loadUsers(false)"
      />
    </div>

    <el-dialog v-model="settingDialogVisible" title="当前产品注册与设备设置" width="460px">
      <el-form v-loading="settingLoading" label-width="150px">
        <el-form-item label="允许账号密码注册">
          <el-switch v-model="settingForm.passwordRegisterEnabled" />
        </el-form-item>
        <el-form-item label="允许账号密码登录">
          <el-switch v-model="settingForm.passwordLoginEnabled" />
        </el-form-item>
        <el-form-item label="同时在线设备上限">
          <el-input-number v-model="settingForm.maxDevices" :min="1" :max="10" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="settingDialogVisible = false">取消</el-button>
        <el-button
          v-if="session.hasPermissions(['product.setting.update'])"
          type="primary"
          :loading="settingLoading"
          @click="saveAuthSetting"
        >
          保存设置
        </el-button>
      </template>
    </el-dialog>

    <el-dialog v-model="createDialogVisible" title="后台新建用户" width="520px">
      <el-form label-width="96px">
        <el-form-item label="用户名" required>
          <el-input v-model="createForm.username" placeholder="3~32 位字母、数字或下划线" />
        </el-form-item>
        <el-form-item label="初始密码" required>
          <el-input
            v-model="createForm.password"
            type="password"
            show-password
            placeholder="8~128 位"
          />
        </el-form-item>
        <el-form-item label="昵称">
          <el-input v-model="createForm.nickname" placeholder="不填默认同用户名" />
        </el-form-item>
        <el-form-item label="手机号">
          <el-input v-model="createForm.phone" placeholder="选填，唯一" />
        </el-form-item>
        <el-form-item label="邮箱">
          <el-input v-model="createForm.email" placeholder="选填，唯一" />
        </el-form-item>
        <el-form-item label="头像 URL">
          <el-input v-model="createForm.avatar" placeholder="选填，http(s)://" />
        </el-form-item>
        <el-form-item label="系统备注">
          <el-input v-model="createForm.remark" type="textarea" :rows="2" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="createDialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="createSubmitting" @click="submitCreateUser">
          确认创建
        </el-button>
      </template>
    </el-dialog>

    <el-dialog v-model="editDialogVisible" :title="`编辑用户：${editForm.username}`" width="520px">
      <el-form label-width="96px">
        <el-form-item label="昵称" required>
          <el-input v-model="editForm.nickname" />
        </el-form-item>
        <el-form-item label="状态">
          <el-radio-group v-model="editForm.status">
            <el-radio :value="PRODUCT_USER_STATUS.ENABLED">正常</el-radio>
            <el-radio :value="PRODUCT_USER_STATUS.DISABLED">停用（立即下线）</el-radio>
          </el-radio-group>
        </el-form-item>
        <el-form-item label="手机号">
          <el-input v-model="editForm.phone" clearable placeholder="留空表示解绑" />
        </el-form-item>
        <el-form-item label="邮箱">
          <el-input v-model="editForm.email" clearable placeholder="留空表示解绑" />
        </el-form-item>
        <el-form-item label="头像 URL">
          <el-input v-model="editForm.avatar" clearable />
        </el-form-item>
        <el-form-item label="系统备注">
          <el-input v-model="editForm.remark" type="textarea" :rows="2" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="editDialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="editSubmitting" @click="submitEditUser">
          保存修改
        </el-button>
      </template>
    </el-dialog>

    <el-drawer
      v-model="sessionsDrawerVisible"
      :title="`在线设备与登录会话 — ${sessionsTargetUser?.username ?? ''}`"
      size="620px"
    >
      <div class="drawer-toolbar">
        <el-switch
          v-model="sessionsActiveOnly"
          active-text="仅看在线设备"
          inactive-text="全部历史记录"
          @change="loadSessions"
        />
        <el-button
          v-if="session.hasPermissions(['product.user.kick'])"
          type="danger"
          size="small"
          plain
          @click="revokeSessions()"
        >
          全部强制下线
        </el-button>
      </div>
      <el-table v-loading="sessionsLoading" :data="sessionsItems" border size="small">
        <el-table-column prop="deviceCode" label="设备码" min-width="140" />
        <el-table-column prop="ip" label="IP" width="120" />
        <el-table-column label="状态" width="90">
          <template #default="{ row }">
            <el-tag :type="row.active ? 'success' : 'info'" size="small">
              {{ row.active ? '在线' : '已失效' }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="失效原因" min-width="130">
          <template #default="{ row }">{{ formatRevokeReason(row.revokeReason) }}</template>
        </el-table-column>
        <el-table-column prop="createdAt" label="登录时间" min-width="160" />
        <el-table-column label="操作" width="84">
          <template #default="{ row }">
            <el-button
              v-if="row.active && session.hasPermissions(['product.user.kick'])"
              size="small"
              type="danger"
              link
              @click="revokeSessions(row.id)"
            >
              下线
            </el-button>
          </template>
        </el-table-column>
      </el-table>
    </el-drawer>

    <el-drawer
      v-model="logsDrawerVisible"
      :title="`用户操作与注销备份日志 — ${logsTargetUser?.username ?? ''}`"
      size="620px"
    >
      <el-table v-loading="logsLoading" :data="logsItems" border size="small">
        <el-table-column prop="id" label="ID" width="70" />
        <el-table-column label="操作类型" width="120">
          <template #default="{ row }">{{ formatUserOperationType(row.type) }}</template>
        </el-table-column>
        <el-table-column prop="operatorName" label="操作人" width="110" />
        <el-table-column prop="ip" label="IP" width="120" />
        <el-table-column prop="createdAt" label="时间" min-width="160" />
        <el-table-column label="变更/备份详情" min-width="200">
          <template #default="{ row }">
            <pre class="log-json">{{ JSON.stringify(row.params ?? {}, null, 2) }}</pre>
          </template>
        </el-table-column>
      </el-table>
      <div v-if="logsHasMore" class="load-more">
        <el-button :loading="logsLoading" @click="loadMoreLogs">加载更多</el-button>
      </div>
    </el-drawer>
  </section>
</template>

<style scoped>
.toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 12px;
}

.actions,
.filter-bar,
.row-actions,
.drawer-toolbar {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  align-items: center;
}

.filter-bar {
  margin-bottom: 16px;
}

.drawer-toolbar {
  justify-content: space-between;
  margin-bottom: 12px;
}

.pager,
.load-more {
  display: flex;
  justify-content: flex-end;
  margin-top: 16px;
}

.log-json {
  margin: 0;
  max-height: 160px;
  overflow: auto;
  font-size: 12px;
  white-space: pre-wrap;
  word-break: break-all;
}
</style>
