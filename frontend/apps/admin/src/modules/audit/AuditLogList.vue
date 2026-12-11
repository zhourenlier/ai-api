<script setup lang="ts">
import { onMounted } from 'vue';
import RequestErrorAlert from '../../shared/RequestErrorAlert.vue';
import { formatDateTime } from '../../shared/format';
import { useAuditLogList } from './useAuditLogList';
const props = defineProps<{ kind: 'login' | 'operation' }>();
const {
  rows,
  loading,
  error,
  detailError,
  detail,
  detailVisible,
  keyword,
  result,
  page,
  pageSize,
  total,
  title,
  keywordPlaceholder,
  load,
  search,
  showDetail,
} = useAuditLogList(props);
onMounted(load);
</script>

<template>
  <section class="page">
    <div class="page-heading">
      <div>
        <p class="eyebrow">审计查询</p>
        <h1>{{ title }}</h1>
      </div>
    </div>
    <el-card shadow="never">
      <div class="toolbar">
        <el-input
          v-model="keyword"
          clearable
          :placeholder="keywordPlaceholder"
          @keyup.enter="search"
        />
        <el-select v-model="result" clearable placeholder="结果">
          <el-option label="成功" value="success" />
          <el-option label="失败" value="failure" />
        </el-select>
        <el-button @click="search">查询</el-button>
      </div>
      <RequestErrorAlert v-if="error" :error="error" />
      <el-skeleton v-if="loading" :rows="6" animated />
      <el-empty v-else-if="!rows.length" description="暂无日志数据" />
      <template v-else>
        <el-table :data="rows" @row-click="showDetail">
          <el-table-column label="时间" min-width="180"
            ><template #default="{ row }">{{
              formatDateTime(row.createdAt)
            }}</template></el-table-column
          >
          <el-table-column prop="account" label="账号" min-width="140" />
          <el-table-column
            prop="action"
            :label="kind === 'operation' ? '操作' : '事件'"
            min-width="180"
          />
          <el-table-column label="结果" width="100">
            <template #default="{ row }"
              ><el-tag :type="row.result === 'success' ? 'success' : 'danger'">{{
                row.result === 'success' ? '成功' : '失败'
              }}</el-tag></template
            >
          </el-table-column>
          <el-table-column prop="ip" label="IP" min-width="130" />
          <el-table-column prop="requestId" label="请求 ID" min-width="210" show-overflow-tooltip />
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

    <el-drawer v-model="detailVisible" title="操作日志详情" size="520px">
      <RequestErrorAlert v-if="detailError" :error="detailError" />
      <el-skeleton v-else-if="!detail" :rows="6" animated />
      <el-descriptions v-else :column="1" border>
        <el-descriptions-item label="账号">{{ detail.actor_username }}</el-descriptions-item>
        <el-descriptions-item label="权限码">{{ detail.permission_code }}</el-descriptions-item>
        <el-descriptions-item label="操作">{{ detail.action }}</el-descriptions-item>
        <el-descriptions-item label="目标"
          >{{ detail.target_type }} / {{ detail.target_id }}</el-descriptions-item
        >
        <el-descriptions-item label="结果">{{ detail.result }}</el-descriptions-item>
        <el-descriptions-item label="错误码">{{ detail.error_code || '-' }}</el-descriptions-item>
        <el-descriptions-item label="请求 ID">{{ detail.request_id }}</el-descriptions-item>
        <el-descriptions-item label="耗时">{{ detail.duration_ms }} ms</el-descriptions-item>
        <el-descriptions-item label="变更摘要">{{
          detail.change_summary || '-'
        }}</el-descriptions-item>
      </el-descriptions>
    </el-drawer>
  </section>
</template>

<style scoped>
.page-heading {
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

.toolbar,
.pagination {
  display: flex;
  align-items: center;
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
</style>
