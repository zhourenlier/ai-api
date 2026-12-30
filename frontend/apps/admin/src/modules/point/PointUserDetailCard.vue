<script setup lang="ts">
import type { AdminUserPointBucket, AdminUserPointsDetail } from '@project/api-client';

defineProps<{
  detail: AdminUserPointsDetail;
  includeInactive: boolean;
  bucketStatusView: (bucket: AdminUserPointBucket) => {
    label: string;
    type: 'success' | 'warning' | 'info' | 'danger';
  };
}>();

const emit = defineEmits<{
  'update:includeInactive': [value: boolean];
  pageChange: [page: number];
}>();
</script>

<template>
  <el-card shadow="never" style="margin-bottom: 16px">
    <template #header>
      <div class="card-header">
        <strong>用户 #{{ detail.userId }} 实时积分与分页批次明细</strong>
        <el-switch
          :model-value="includeInactive"
          active-text="显示已过期/已耗尽批次"
          inactive-text="仅有效批次"
          @update:model-value="emit('update:includeInactive', Boolean($event))"
        />
      </div>
    </template>
    <div class="summary-row">
      <span>
        总可用：<strong>{{ detail.availableBalance }}</strong>
      </span>
      <span>
        永久积分：<strong>{{ detail.permanentBalance }}</strong>
      </span>
      <span>
        临时积分：<strong>{{ detail.temporaryBalance }}</strong>
      </span>
      <span>
        活动积分：<strong>{{ detail.activityBalance }}</strong>
      </span>
      <span>
        预冻结中：<strong>{{ detail.frozenBalance }}</strong>
      </span>
      <span>
        在途待扣：<strong>{{ detail.pendingDeduct }}</strong>
      </span>
    </div>
    <el-table :data="detail.buckets" border size="small">
      <el-table-column prop="id" label="批次 ID" width="90" />
      <el-table-column prop="pointTypeLabel" label="性质" width="95" />
      <el-table-column prop="bizTypeLabel" label="业务类型" width="110" />
      <el-table-column prop="balance" label="总余额" width="95" />
      <el-table-column prop="frozen" label="冻结中" width="90" />
      <el-table-column prop="totalPoints" label="累计/初始" width="100" />
      <el-table-column label="状态" width="95">
        <template #default="{ row }">
          <el-tag :type="bucketStatusView(row).type" size="small">
            {{ bucketStatusView(row).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column prop="expireAt" label="过期时间" min-width="165" />
      <el-table-column prop="sourceRef" label="来源单号" min-width="140" />
      <el-table-column prop="remark" label="备注" min-width="150" />
    </el-table>
    <div v-if="detail.bucketTotal > detail.bucketPageSize" class="pagination">
      <el-pagination
        :current-page="detail.bucketPage"
        :page-size="detail.bucketPageSize"
        layout="total, prev, pager, next"
        :total="detail.bucketTotal"
        @current-change="emit('pageChange', $event)"
      />
    </div>
  </el-card>
</template>

<style scoped>
.card-header {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
}

.summary-row {
  display: flex;
  flex-wrap: wrap;
  gap: 14px;
  margin-bottom: 10px;
}

.pagination {
  display: flex;
  justify-content: flex-end;
  margin-top: 12px;
}
</style>
