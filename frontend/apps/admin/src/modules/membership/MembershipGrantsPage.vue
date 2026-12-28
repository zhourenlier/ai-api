<script setup lang="ts">
import RequestErrorAlert from '../../shared/RequestErrorAlert.vue';
import { MEMBERSHIP_VERSION_OPTIONS, PLAN_DURATION_UNIT_OPTIONS } from '../plan/plan-form';
import { formatVersionLabel, useMembershipGrantsPage } from './useMembershipGrantsPage';

const {
  session,
  productStore,
  loading,
  error,
  grants,
  total,
  page,
  filterUserId,
  filterOrderNo,
  lookupUserId,
  userMembership,
  dialogVisible,
  submitting,
  form,
  loadGrants,
  lookupUserMembership,
  submitGrant,
  handleRevoke,
} = useMembershipGrantsPage();
</script>

<template>
  <section class="page-panel">
    <div class="toolbar">
      <h2>会员授权管理</h2>
      <el-button
        v-if="session.hasPermissions(['product.membership.grant'])"
        type="success"
        :disabled="!productStore.currentProductKey"
        @click="dialogVisible = true"
      >
        手动授予会员
      </el-button>
    </div>

    <el-alert
      v-if="!productStore.currentProductKey"
      type="warning"
      :closable="false"
      title="请先在顶部产品切换器中选择一个已就绪的产品。"
      style="margin-bottom: 16px"
    />
    <RequestErrorAlert :error="error" />

    <el-card shadow="never" style="margin-bottom: 16px">
      <div class="lookup-row">
        <span>查询用户实时会员状态：</span>
        <el-input-number v-model="lookupUserId" :min="1" size="small" />
        <el-button size="small" type="primary" @click="lookupUserMembership">查询</el-button>
        <template v-if="userMembership">
          <el-tag :type="userMembership.isMember ? 'success' : 'info'">
            {{ userMembership.isMember ? '有效会员' : '非会员' }}
          </el-tag>
          <el-tag v-if="userMembership.status === 1" type="warning">永久会员 (status=1)</el-tag>
          <span class="meta-text">
            版本：{{ formatVersionLabel(userMembership.version) }} · 预留等级：{{
              userMembership.level
            }}
            <template v-if="userMembership.expireAt">
              · 总到期：{{ userMembership.expireAt }}</template
            >
          </span>
        </template>
      </div>
    </el-card>

    <div class="filter-bar">
      <el-input
        v-model="filterUserId"
        clearable
        placeholder="按用户 ID 筛选"
        style="width: 160px"
      />
      <el-input v-model="filterOrderNo" clearable placeholder="按订单号筛选" style="width: 220px" />
      <el-button type="primary" @click="loadGrants">查询账本</el-button>
    </div>

    <el-table v-loading="loading" :data="grants" border>
      <el-table-column prop="id" label="ID" width="70" />
      <el-table-column prop="userId" label="用户 ID" width="90" />
      <el-table-column label="来源" width="110">
        <template #default="{ row }">
          <el-tag size="small" :type="row.sourceType === 1 ? 'primary' : 'warning'">
            {{ row.sourceType === 1 ? '订单购买' : '管理员授权' }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column label="版本 / 时长" min-width="180">
        <template #default="{ row }">
          {{ formatVersionLabel(row.version) }} ·
          {{ row.isLifetime ? '永久' : `${row.durationValue} ${row.durationUnit}` }}
        </template>
      </el-table-column>
      <el-table-column prop="orderNo" label="关联订单号" min-width="170" />
      <el-table-column label="状态" width="96">
        <template #default="{ row }">
          <el-tag size="small" :type="row.status === 1 ? 'success' : 'info'">
            {{ row.status === 1 ? '生效中' : '已撤销' }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column prop="remark" label="备注" min-width="140" />
      <el-table-column prop="createdAt" label="授权时间" width="180" />
      <el-table-column label="操作" width="110" fixed="right">
        <template #default="{ row }">
          <el-button
            v-if="row.status === 1 && session.hasPermissions(['product.membership.revoke'])"
            size="small"
            type="danger"
            plain
            @click="handleRevoke(row)"
          >
            撤销
          </el-button>
        </template>
      </el-table-column>
    </el-table>

    <div class="pagination">
      <el-pagination
        v-model:current-page="page"
        :page-size="20"
        layout="total, prev, pager, next"
        :total="total"
        @current-change="loadGrants"
      />
    </div>

    <el-dialog v-model="dialogVisible" title="管理员手动授予会员版本" width="480px">
      <el-form label-width="100px">
        <el-form-item label="目标用户 ID" required>
          <el-input-number v-model="form.userId" :min="1" style="width: 100%" />
        </el-form-item>
        <el-form-item label="会员版本" required>
          <el-select v-model="form.version" style="width: 100%">
            <el-option
              v-for="opt in MEMBERSHIP_VERSION_OPTIONS"
              :key="opt.value"
              :label="opt.label"
              :value="opt.value"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="时长单位" required>
          <el-select v-model="form.durationUnit" style="width: 100%">
            <el-option
              v-for="opt in PLAN_DURATION_UNIT_OPTIONS"
              :key="opt.value"
              :label="opt.label"
              :value="opt.value"
            />
          </el-select>
        </el-form-item>
        <el-form-item v-if="form.durationUnit !== 'lifetime'" label="时长数值" required>
          <el-input-number v-model="form.durationValue" :min="1" style="width: 100%" />
        </el-form-item>
        <el-form-item label="备注">
          <el-input v-model="form.remark" placeholder="如 客服补偿开通" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="submitting" @click="submitGrant">确认授权</el-button>
      </template>
    </el-dialog>
  </section>
</template>

<style scoped>
.toolbar,
.filter-bar,
.lookup-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 10px;
  margin-bottom: 14px;
}
.toolbar {
  justify-content: space-between;
}
.lookup-row {
  margin-bottom: 0;
}
.meta-text {
  color: #667085;
  font-size: 13px;
}
.pagination {
  display: flex;
  justify-content: flex-end;
  margin-top: 16px;
}
</style>
