<script setup lang="ts" generic="TRow extends PlanRowBase, TInfo extends object">
/**
 * 模块说明：管理后台会员套餐与积分套餐共享的列表查询、表格展示与编辑弹窗壳组件。
 */
import type { PlanStatus } from '@project/api-client';
import type { Ref } from 'vue';
import AdminPagination from '../../shared/AdminPagination.vue';
import ProductContextBanner from '../../shared/ProductContextBanner.vue';
import RequestErrorAlert from '../../shared/RequestErrorAlert.vue';
import {
  PLAN_STATUS,
  PLAN_STATUS_OPTIONS,
  formatPlanStatus,
  planStatusTagType,
} from '../../shared/status';
import PlanBaseFields from './PlanBaseFields.vue';
import PlanPaymentFields from './PlanPaymentFields.vue';
import { formatPriceCents, type PlanBaseFormState } from './plan-form';
import type { PlanRowBase } from './usePlanCrudPage';

interface PlanCrudLike {
  session: { hasPermissions: (codes: readonly string[]) => boolean };
  productStore: { currentProductKey: string };
  items: Ref<TRow[]>;
  total: Ref<number>;
  page: Ref<number>;
  pageSize: Ref<number>;
  loading: Ref<boolean>;
  error: Ref<unknown>;
  keyword: Ref<string>;
  statusFilter: Ref<'' | PlanStatus>;
  iosProductIdFilter: Ref<string>;
  wechatMchIdFilter: Ref<string>;
  alipayMchIdFilter: Ref<string>;
  dialogVisible: Ref<boolean>;
  editingId: Ref<number | null>;
  submitting: Ref<boolean>;
  baseForm: Ref<PlanBaseFormState>;
  infoForm: Ref<TInfo>;
  loadPlans: () => Promise<void>;
  handleSearch: () => void;
  handleReset: () => void;
  openCreateDialog: () => void;
  openEditDialog: (row: TRow) => void;
  submitForm: () => Promise<void>;
  toggleStatus: (row: TRow) => Promise<void>;
  handleSoftDelete: (row: TRow) => Promise<void>;
}

const props = defineProps<{
  /** 页面主标题（如“会员套餐”/“积分套餐”）。 */
  title: string;
  /** 新增按钮与弹窗文案中的实体名称。 */
  entityLabel: string;
  /** 权益列标题。 */
  benefitColumnLabel: string;
  /** 弹窗中权益分节标题。 */
  planInfoSectionTitle: string;
  /** 权限码前缀（如 product.plan.membership 或 product.plan.points）。 */
  permissionPrefix: string;
  /** 由 usePlanCrudPage 创建的页面状态与方法集合。 */
  crud: PlanCrudLike;
}>();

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
} = props.crud;
</script>

<template>
  <section class="page-panel">
    <div class="toolbar">
      <h2>{{ title }}</h2>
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
          v-if="session.hasPermissions([`${permissionPrefix}.create`])"
          type="success"
          :disabled="!productStore.currentProductKey"
          @click="openCreateDialog"
        >
          新增{{ entityLabel }}
        </el-button>
      </div>
    </div>

    <ProductContextBanner />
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
      <el-table-column :label="benefitColumnLabel" min-width="180">
        <template #default="{ row }">
          <slot name="benefit-column" :row="row" />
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
            v-if="session.hasPermissions([`${permissionPrefix}.update`])"
            size="small"
            type="primary"
            plain
            @click="openEditDialog(row)"
          >
            编辑
          </el-button>
          <el-button
            v-if="session.hasPermissions([`${permissionPrefix}.update`])"
            size="small"
            plain
            @click="toggleStatus(row)"
          >
            {{ row.status === PLAN_STATUS.ENABLED ? '禁用' : '启用' }}
          </el-button>
          <el-button
            v-if="session.hasPermissions([`${permissionPrefix}.delete`])"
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

    <AdminPagination v-model:page="page" :page-size="pageSize" :total="total" @change="loadPlans" />

    <el-dialog
      v-model="dialogVisible"
      :title="editingId === null ? `新增${entityLabel}` : `编辑${entityLabel}`"
      width="740px"
    >
      <el-form label-width="108px">
        <PlanBaseFields v-model="baseForm" />

        <el-divider content-position="left">{{ planInfoSectionTitle }}</el-divider>

        <slot name="plan-info-fields" :info-form="infoForm" />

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
</style>
