<script setup lang="ts">
import RequestErrorAlert from '../../shared/RequestErrorAlert.vue';
import {
  PLAN_STATUS,
  PLAN_STATUS_OPTIONS,
  formatPlanStatus,
  planStatusTagType,
} from '../../shared/status';
import PlanBaseFields from './PlanBaseFields.vue';
import PlanPaymentFields from './PlanPaymentFields.vue';
import { formatPriceCents } from './plan-form';
import { usePointsPlansPage } from './usePointsPlansPage';

const {
  session,
  productStore,
  items,
  total,
  page,
  pageSize,
  loading,
  error,
  keyword,
  statusFilter,
  iosProductIdFilter,
  wechatMchIdFilter,
  alipayMchIdFilter,
  dialogVisible,
  editingId,
  submitting,
  baseForm,
  infoForm,
  loadPlans,
  handleSearch,
  handleReset,
  openCreateDialog,
  openEditDialog,
  submitForm,
  toggleStatus,
  handleSoftDelete,
} = usePointsPlansPage();
</script>

<template>
  <section class="page-panel">
    <div class="toolbar">
      <h2>积分套餐</h2>
      <div class="actions">
        <el-input
          v-model="keyword"
          clearable
          placeholder="名称 / 编码 / 副标题"
          style="width: 190px"
          @keyup.enter="handleSearch"
        />
        <el-select v-model="statusFilter" clearable placeholder="状态" style="width: 110px">
          <el-option
            v-for="opt in PLAN_STATUS_OPTIONS"
            :key="opt.value"
            :label="opt.label"
            :value="opt.value"
          />
        </el-select>
        <el-input
          v-model="iosProductIdFilter"
          clearable
          placeholder="iOS 商品 ID"
          style="width: 160px"
          @keyup.enter="handleSearch"
        />
        <el-input
          v-model="wechatMchIdFilter"
          clearable
          placeholder="微信商户号"
          style="width: 145px"
          @keyup.enter="handleSearch"
        />
        <el-input
          v-model="alipayMchIdFilter"
          clearable
          placeholder="支付宝商户号"
          style="width: 145px"
          @keyup.enter="handleSearch"
        />
        <el-button type="primary" @click="handleSearch">查询</el-button>
        <el-button @click="handleReset">重置</el-button>
        <el-button
          v-if="session.hasPermissions(['product.plan.points.create'])"
          type="success"
          :disabled="!productStore.currentProductKey"
          @click="openCreateDialog"
        >
          新增积分套餐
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
      <el-table-column prop="id" label="ID" width="72" />
      <el-table-column label="套餐信息" min-width="210">
        <template #default="{ row }">
          <div class="plan-title-row">
            <strong>{{ row.name }}</strong>
            <el-tag v-if="row.badge" size="small" type="warning">{{ row.badge }}</el-tag>
          </div>
          <div class="plan-meta">编码：{{ row.code }}</div>
          <div v-if="row.subtitle" class="plan-meta">{{ row.subtitle }}</div>
        </template>
      </el-table-column>
      <el-table-column label="价格 / 划线价" width="150">
        <template #default="{ row }">
          <div class="price-current">{{ formatPriceCents(row.priceCents, row.currency) }}</div>
          <div v-if="row.originalPriceCents > 0" class="price-original">
            {{ formatPriceCents(row.originalPriceCents, row.currency) }}
          </div>
        </template>
      </el-table-column>
      <el-table-column label="积分权益" min-width="180">
        <template #default="{ row }">
          <div>
            基础 {{ row.planInfo.points }} 积分
            <span v-if="row.planInfo.bonusPoints > 0">
              + 赠 {{ row.planInfo.bonusPoints }} 积分
            </span>
          </div>
          <div class="plan-meta">
            {{
              row.planInfo.expireDays > 0 ? `有效期 ${row.planInfo.expireDays} 天` : '积分永久有效'
            }}
          </div>
        </template>
      </el-table-column>
      <el-table-column label="支付扩展" min-width="190">
        <template #default="{ row }">
          <div v-if="row.paymentConfig.iosProductId" class="plan-meta">
            iOS：{{ row.paymentConfig.iosProductId }}
          </div>
          <div v-if="row.paymentConfig.wechatMchId" class="plan-meta">
            微信商户：{{ row.paymentConfig.wechatMchId }}
          </div>
          <div v-if="row.paymentConfig.alipayMchId" class="plan-meta">
            支付宝商户：{{ row.paymentConfig.alipayMchId }}
          </div>
          <span
            v-if="
              !row.paymentConfig.iosProductId &&
              !row.paymentConfig.wechatMchId &&
              !row.paymentConfig.alipayMchId
            "
            class="plan-meta"
          >
            默认通道
          </span>
        </template>
      </el-table-column>
      <el-table-column prop="sortOrder" label="排序" width="76" />
      <el-table-column label="状态" width="90">
        <template #default="{ row }">
          <el-tag :type="planStatusTagType(row.status)" size="small">
            {{ formatPlanStatus(row.status) }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column label="操作" width="210" fixed="right">
        <template #default="{ row }">
          <el-button
            v-if="session.hasPermissions(['product.plan.points.update'])"
            size="small"
            type="primary"
            plain
            @click="openEditDialog(row)"
          >
            编辑
          </el-button>
          <el-button
            v-if="session.hasPermissions(['product.plan.points.update'])"
            size="small"
            plain
            @click="toggleStatus(row)"
          >
            {{ row.status === PLAN_STATUS.ENABLED ? '禁用' : '启用' }}
          </el-button>
          <el-button
            v-if="session.hasPermissions(['product.plan.points.delete'])"
            size="small"
            type="danger"
            plain
            @click="handleSoftDelete(row)"
          >
            删除
          </el-button>
        </template>
      </el-table-column>
    </el-table>

    <div class="pagination">
      <el-pagination
        v-model:current-page="page"
        v-model:page-size="pageSize"
        layout="total, prev, pager, next"
        :total="total"
        @current-change="loadPlans"
      />
    </div>

    <el-dialog
      v-model="dialogVisible"
      :title="editingId === null ? '新增积分套餐' : '编辑积分套餐'"
      width="740px"
    >
      <el-form label-width="108px">
        <PlanBaseFields v-model="baseForm" />

        <el-divider content-position="left">积分套餐权益信息（planInfo）</el-divider>

        <el-row :gutter="16">
          <el-col :span="8">
            <el-form-item label="基础积分数" required>
              <el-input-number v-model="infoForm.points" :min="1" style="width: 100%" />
            </el-form-item>
          </el-col>
          <el-col :span="8">
            <el-form-item label="额外赠送积分">
              <el-input-number v-model="infoForm.bonusPoints" :min="0" style="width: 100%" />
            </el-form-item>
          </el-col>
          <el-col :span="8">
            <el-form-item label="有效天数">
              <el-input-number
                v-model="infoForm.expireDays"
                :min="0"
                placeholder="0 表示永久有效"
                style="width: 100%"
              />
            </el-form-item>
          </el-col>
        </el-row>

        <PlanPaymentFields v-model="baseForm" />
      </el-form>
      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="submitting" @click="submitForm">保存</el-button>
      </template>
    </el-dialog>
  </section>
</template>

<style scoped>
.toolbar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 16px;
}

.actions {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}

.plan-title-row {
  display: flex;
  align-items: center;
  gap: 8px;
}

.plan-meta {
  color: #667085;
  font-size: 12px;
}

.price-current {
  font-weight: 600;
  color: #d92d20;
}

.price-original {
  color: #98a2b3;
  font-size: 12px;
  text-decoration: line-through;
}

.pagination {
  display: flex;
  justify-content: flex-end;
  margin-top: 16px;
}
</style>
