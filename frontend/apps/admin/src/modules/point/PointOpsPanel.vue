<script setup lang="ts">
import type { AdminPointOpItem } from '@project/api-client';

const filter = defineModel<{
  userId: string;
  opType: number | undefined;
  status: number | undefined;
  idempotencyKey: string;
}>('filter', { required: true });

defineProps<{
  loading: boolean;
  items: AdminPointOpItem[];
  total: number;
  page: number;
  pageSize: number;
  canRequeue: boolean;
}>();

const emit = defineEmits<{
  search: [];
  pageChange: [page: number];
  requeue: [row: AdminPointOpItem];
}>();

/** 按操作单状态返回 Element Plus Tag 语义色。 */
function opStatusTagType(status: number): 'success' | 'warning' | 'danger' | 'info' | 'primary' {
  if (status === 2) return 'success';
  if (status === 3) return 'danger';
  if (status === 4) return 'warning';
  if (status === 5) return 'info';
  return 'primary';
}
</script>

<template>
  <div>
    <div class="filter-row">
      <el-input v-model="filter.userId" clearable placeholder="用户 ID" style="width: 110px" />
      <el-select v-model="filter.opType" clearable placeholder="操作类型" style="width: 125px">
        <el-option :value="1" label="deduct 扣减" />
        <el-option :value="2" label="refund 回退" />
        <el-option :value="3" label="grant 发放" />
        <el-option :value="4" label="freeze 预冻结" />
        <el-option :value="5" label="settle 结算" />
        <el-option :value="6" label="unfreeze 解冻" />
      </el-select>
      <el-select v-model="filter.status" clearable placeholder="单据状态" style="width: 125px">
        <el-option :value="1" label="处理中 (Pending)" />
        <el-option :value="2" label="已完成 (Succeeded)" />
        <el-option :value="3" label="已失败 (Failed)" />
        <el-option :value="4" label="已冻结 (Frozen)" />
        <el-option :value="5" label="已解冻取消" />
      </el-select>
      <el-input
        v-model="filter.idempotencyKey"
        clearable
        placeholder="幂等键精确查"
        style="width: 200px"
      />
      <el-button type="primary" @click="emit('search')">查询操作单</el-button>
    </div>

    <el-table v-loading="loading" :data="items" border size="small">
      <el-table-column prop="id" label="ID" width="72" />
      <el-table-column prop="userId" label="用户 ID" width="84" />
      <el-table-column prop="opTypeName" label="操作" width="90" />
      <el-table-column prop="bizTypeLabel" label="业务类型" width="110" />
      <el-table-column label="申请 / 实效" width="125">
        <template #default="{ row }">
          {{ row.points }} / <strong>{{ row.actualPoints }}</strong>
        </template>
      </el-table-column>
      <el-table-column label="状态" width="105">
        <template #default="{ row }">
          <el-tag :type="opStatusTagType(row.status)" size="small">
            {{ row.statusLabel }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column prop="idempotencyKey" label="幂等键" min-width="165" show-overflow-tooltip />
      <el-table-column
        prop="refIdempotencyKey"
        label="关联幂等键"
        min-width="140"
        show-overflow-tooltip
      />
      <el-table-column
        prop="remark"
        label="备注 / 失败原因"
        min-width="175"
        show-overflow-tooltip
      />
      <el-table-column prop="createdAt" label="创建时间" min-width="165" />
      <el-table-column label="操作" width="95" fixed="right">
        <template #default="{ row }">
          <el-button
            v-if="canRequeue && row.status === 1 && row.opType <= 3"
            size="small"
            type="warning"
            plain
            @click="emit('requeue', row)"
          >
            重推
          </el-button>
          <span v-else class="muted">-</span>
        </template>
      </el-table-column>
    </el-table>

    <div class="pagination">
      <el-pagination
        :current-page="page"
        :page-size="pageSize"
        layout="total, prev, pager, next"
        :total="total"
        @current-change="emit('pageChange', $event)"
      />
    </div>
  </div>
</template>

<style scoped>
.filter-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 10px;
  margin-bottom: 12px;
}

.pagination {
  display: flex;
  justify-content: flex-end;
  margin-top: 14px;
}

.muted {
  color: #98a2b3;
}
</style>
