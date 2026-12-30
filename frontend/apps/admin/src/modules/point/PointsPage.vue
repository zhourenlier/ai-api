<script setup lang="ts">
import ProductContextBanner from '../../shared/ProductContextBanner.vue';
import RequestErrorAlert from '../../shared/RequestErrorAlert.vue';
import PointOpsPanel from './PointOpsPanel.vue';
import PointUserDetailCard from './PointUserDetailCard.vue';
import { usePointsPage } from './usePointsPage';

const {
  session,
  productStore,
  activeTab,
  loading,
  error,
  logs,
  total,
  page,
  pageSize,
  filter,
  inspectUserId,
  inspectLoading,
  bucketIncludeInactive,
  userDetail,
  grantVisible,
  grantSubmitting,
  grantForm,
  deductVisible,
  deductSubmitting,
  deductForm,
  settingVisible,
  settingSubmitting,
  settingForm,
  opsLoading,
  ops,
  opsTotal,
  opsPage,
  opsPageSize,
  opsFilter,
  loadLogs,
  loadUserPoints,
  handleBucketInactiveToggle,
  handleBucketPageChange,
  openGrantDialog,
  submitGrant,
  openDeductDialog,
  submitDeduct,
  openSettingDialog,
  submitSetting,
  handleSearch,
  handleOpsSearch,
  handleOpsPageChange,
  handleRequeueOp,
  bucketStatusView,
} = usePointsPage();
</script>

<template>
  <section class="page-panel">
    <div class="toolbar">
      <h2>会员积分</h2>
      <div class="actions">
        <el-input
          v-model="inspectUserId"
          placeholder="输入用户 ID 查批次"
          style="width: 170px"
          @keyup.enter="loadUserPoints(true)"
        />
        <el-button :loading="inspectLoading" @click="loadUserPoints(true)">查用户积分</el-button>
        <el-button
          v-if="session.hasPermissions(['product.setting.read'])"
          :disabled="!productStore.currentProductKey"
          @click="openSettingDialog"
        >
          活动积分规则
        </el-button>
        <el-button
          v-if="session.hasPermissions(['product.points.grant'])"
          type="success"
          :disabled="!productStore.currentProductKey"
          @click="openGrantDialog"
        >
          手动发放积分
        </el-button>
        <el-button
          v-if="session.hasPermissions(['product.points.deduct'])"
          type="danger"
          plain
          :disabled="!productStore.currentProductKey"
          @click="openDeductDialog"
        >
          手动核减积分
        </el-button>
      </div>
    </div>

    <ProductContextBanner />
    <RequestErrorAlert :error="error" />

    <PointUserDetailCard
      v-if="userDetail"
      :detail="userDetail"
      :include-inactive="bucketIncludeInactive"
      :bucket-status-view="bucketStatusView"
      @update:include-inactive="handleBucketInactiveToggle"
      @page-change="handleBucketPageChange"
    />

    <el-tabs v-model="activeTab">
      <el-tab-pane label="年度流水明细" name="logs">
        <div class="filter-row">
          <el-input-number v-model="filter.year" :min="2020" :max="2100" style="width: 120px" />
          <el-input v-model="filter.userId" clearable placeholder="用户 ID" style="width: 120px" />
          <el-select v-model="filter.bizType" clearable placeholder="业务类型" style="width: 140px">
            <el-option :value="1" label="套餐购买" />
            <el-option :value="2" label="套餐赠送" />
            <el-option :value="3" label="系统发放" />
            <el-option :value="4" label="活动积分" />
            <el-option :value="5" label="业务消费" />
            <el-option :value="6" label="消费回退" />
            <el-option :value="7" label="订单退款回收" />
            <el-option :value="8" label="到期失效" />
            <el-option :value="9" label="后台核减" />
            <el-option :value="10" label="账号注销清零" />
          </el-select>
          <el-select
            v-model="filter.direction"
            clearable
            placeholder="收支方向"
            style="width: 110px"
          >
            <el-option :value="1" label="增加 (+)" />
            <el-option :value="2" label="扣减 (-)" />
          </el-select>
          <el-input
            v-model="filter.idempotencyKey"
            clearable
            placeholder="幂等键"
            style="width: 180px"
          />
          <el-button type="primary" @click="handleSearch">查询年度流水</el-button>
        </div>

        <el-table v-loading="loading" :data="logs" border>
          <el-table-column prop="id" label="ID" width="80" />
          <el-table-column prop="userId" label="用户 ID" width="90" />
          <el-table-column prop="bucketId" label="批次 ID" width="90" />
          <el-table-column prop="pointTypeLabel" label="性质" width="95" />
          <el-table-column prop="bizTypeLabel" label="业务类型" width="115" />
          <el-table-column label="变动" width="110">
            <template #default="{ row }">
              <el-tag :type="row.direction === 1 ? 'success' : 'danger'" size="small">
                {{ row.direction === 1 ? '+' : '-' }}{{ row.points }}
              </el-tag>
            </template>
          </el-table-column>
          <el-table-column prop="bucketBalanceAfter" label="批次余额" width="105" />
          <el-table-column prop="idempotencyKey" label="幂等键" min-width="150" />
          <el-table-column prop="remark" label="备注" min-width="160" />
          <el-table-column prop="createdAt" label="时间" min-width="170" />
        </el-table>

        <div class="pagination">
          <el-pagination
            v-model:current-page="page"
            v-model:page-size="pageSize"
            layout="total, prev, pager, next"
            :total="total"
            @current-change="loadLogs"
          />
        </div>
      </el-tab-pane>

      <el-tab-pane label="操作凭证 / 失败与冻结监控" name="ops">
        <PointOpsPanel
          v-model:filter="opsFilter"
          :loading="opsLoading"
          :items="ops"
          :total="opsTotal"
          :page="opsPage"
          :page-size="opsPageSize"
          :can-requeue="session.hasPermissions(['product.points.grant'])"
          @search="handleOpsSearch"
          @page-change="handleOpsPageChange"
          @requeue="handleRequeueOp"
        />
      </el-tab-pane>
    </el-tabs>

    <el-dialog v-model="grantVisible" title="手动发放用户积分" width="520px">
      <el-form label-width="110px">
        <el-form-item label="目标用户 ID" required>
          <el-input-number v-model="grantForm.userId" :min="1" style="width: 100%" />
        </el-form-item>
        <el-form-item label="业务类型" required>
          <el-select v-model="grantForm.bizType" style="width: 100%">
            <el-option :value="3" label="系统/后台发放" />
            <el-option :value="4" label="活动积分（受上限与续期规则控制）" />
            <el-option :value="2" label="套餐赠送补发" />
          </el-select>
        </el-form-item>
        <el-form-item v-if="grantForm.bizType !== 4" label="积分性质" required>
          <el-radio-group v-model="grantForm.pointType">
            <el-radio :value="1">永久积分</el-radio>
            <el-radio :value="2">临时积分</el-radio>
          </el-radio-group>
        </el-form-item>
        <el-form-item
          v-if="grantForm.pointType === 2 && grantForm.bizType !== 4"
          label="有效天数"
          required
        >
          <el-input-number v-model="grantForm.expireDays" :min="1" style="width: 100%" />
        </el-form-item>
        <el-form-item label="发放积分数" required>
          <el-input-number
            v-model="grantForm.points"
            :min="0.01"
            :precision="2"
            :step="1"
            style="width: 100%"
          />
        </el-form-item>
        <el-form-item label="备注">
          <el-input v-model="grantForm.remark" maxlength="255" placeholder="发放原因说明" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="grantVisible = false">取消</el-button>
        <el-button type="primary" :loading="grantSubmitting" @click="submitGrant">
          确认发放
        </el-button>
      </template>
    </el-dialog>

    <el-dialog v-model="deductVisible" title="手动核减/冲正用户积分" width="520px">
      <el-form label-width="125px">
        <el-form-item label="目标用户 ID" required>
          <el-input-number v-model="deductForm.userId" :min="1" style="width: 100%" />
        </el-form-item>
        <el-form-item label="核减积分数" required>
          <el-input-number
            v-model="deductForm.points"
            :min="0.01"
            :precision="2"
            :step="1"
            style="width: 100%"
          />
        </el-form-item>
        <el-form-item label="不足时扣尽余额">
          <el-switch
            v-model="deductForm.allowPartial"
            active-text="扣至 0 为止（不产生负分）"
            inactive-text="余额不足报错拦截"
          />
        </el-form-item>
        <el-form-item label="核减原因备注" required>
          <el-input
            v-model="deductForm.remark"
            maxlength="255"
            placeholder="请填写冲正或核减原因（必填）"
          />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="deductVisible = false">取消</el-button>
        <el-button type="danger" :loading="deductSubmitting" @click="submitDeduct">
          确认核减
        </el-button>
      </template>
    </el-dialog>

    <el-dialog v-model="settingVisible" title="活动积分全局规则设置" width="480px">
      <el-form label-width="130px">
        <el-form-item label="活动积分上限" required>
          <el-input-number
            v-model="settingForm.activityMaxPoints"
            :min="0"
            :precision="2"
            :step="10"
            :disabled="!session.hasPermissions(['product.setting.update'])"
            style="width: 100%"
          />
        </el-form-item>
        <el-form-item label="每次增分有效天数" required>
          <el-input-number
            v-model="settingForm.activityExpireDays"
            :min="1"
            :max="3650"
            :disabled="!session.hasPermissions(['product.setting.update'])"
            style="width: 100%"
          />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="settingVisible = false">关闭</el-button>
        <el-button
          v-if="session.hasPermissions(['product.setting.update'])"
          type="primary"
          :loading="settingSubmitting"
          @click="submitSetting"
        >
          保存配置
        </el-button>
      </template>
    </el-dialog>
  </section>
</template>

<style scoped>
.toolbar,
.filter-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  margin-bottom: 14px;
}

.filter-row {
  justify-content: flex-start;
}

.actions {
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
}

.pagination {
  display: flex;
  justify-content: flex-end;
  margin-top: 16px;
}
</style>
