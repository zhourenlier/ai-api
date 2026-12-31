<script setup lang="ts">
import { computed, onMounted } from 'vue';
import { useAdminSessionStore } from '../auth/session';
import RequestErrorAlert from '../../shared/RequestErrorAlert.vue';
import DashboardChart from './DashboardChart.vue';
import { formatYuan, useDashboardPage } from './useDashboardPage';

const session = useAdminSessionStore();
const permissionCount = computed(() => session.permissions.length);

const {
  productStore,
  canViewPlatform,
  canViewProduct,
  hasDashboardAccess,
  mode,
  dateRange,
  loading,
  error,
  platformData,
  productData,
  activeSummary,
  revenueChartOption,
  userChartOption,
  funnelChartOption,
  applyQuickDays,
  load,
} = useDashboardPage();

onMounted(() => {
  void load();
});
</script>

<template>
  <section class="dashboard">
    <div class="page-heading">
      <div>
        <p class="eyebrow">工作台</p>
        <h1>欢迎回来，{{ session.principal?.displayName ?? '管理员' }}</h1>
        <p>实时掌握多产品经营趋势、付费转化与渠道表现。</p>
      </div>
      <div v-if="hasDashboardAccess" class="controls">
        <el-radio-group
          v-if="canViewPlatform && canViewProduct"
          v-model="mode"
          size="small"
          @change="load"
        >
          <el-radio-button value="platform">平台全局总览</el-radio-button>
          <el-radio-button value="product">当前产品经营</el-radio-button>
        </el-radio-group>
        <el-button-group size="small">
          <el-button @click="applyQuickDays(7)">近 7 天</el-button>
          <el-button @click="applyQuickDays(30)">近 30 天</el-button>
        </el-button-group>
        <el-date-picker
          v-model="dateRange"
          type="daterange"
          value-format="YYYY-MM-DD"
          size="small"
          :clearable="false"
          start-placeholder="开始日期"
          end-placeholder="结束日期"
          @change="load"
        />
      </div>
    </div>

    <div v-if="!hasDashboardAccess" class="summary-grid">
      <el-card shadow="never">
        <p class="metric-label">当前账号</p>
        <p class="metric-value">{{ session.principal?.username ?? '-' }}</p>
      </el-card>
      <el-card shadow="never">
        <p class="metric-label">有效权限</p>
        <p class="metric-value">{{ permissionCount }}</p>
      </el-card>
      <el-card shadow="never">
        <p class="metric-label">会话状态</p>
        <el-tag type="success">已认证</el-tag>
      </el-card>
    </div>

    <template v-else>
      <el-alert
        v-if="mode === 'product' && !productStore.currentProductKey"
        title="请先在顶部选择要查看的产品。"
        type="info"
        :closable="false"
        style="margin-bottom: 16px"
      />
      <RequestErrorAlert v-if="error" :error="error" />
      <el-skeleton v-if="loading && !activeSummary" :rows="6" animated />

      <template v-else-if="activeSummary">
        <div class="kpi-grid">
          <el-card shadow="never">
            <p class="metric-label">净营收</p>
            <p class="metric-value primary">{{ formatYuan(activeSummary.netAmountCents) }}</p>
          </el-card>
          <el-card shadow="never">
            <p class="metric-label">实付总额</p>
            <p class="metric-value">{{ formatYuan(activeSummary.paidAmountCents) }}</p>
          </el-card>
          <el-card shadow="never">
            <p class="metric-label">退款总额</p>
            <p class="metric-value">{{ formatYuan(activeSummary.refundAmountCents) }}</p>
          </el-card>
          <el-card shadow="never">
            <p class="metric-label">新增用户</p>
            <p class="metric-value">{{ activeSummary.newUsers }}</p>
          </el-card>
          <el-card shadow="never">
            <p class="metric-label">累计日活（DAU）</p>
            <p class="metric-value">{{ activeSummary.totalDau }}</p>
          </el-card>
          <el-card shadow="never">
            <p class="metric-label">付费订单 / 转化率</p>
            <p class="metric-value">
              {{ activeSummary.paidOrders }} 单 / {{ activeSummary.payConversionRate }}%
            </p>
          </el-card>
        </div>

        <div class="charts-grid">
          <el-card shadow="never">
            <template #header>营收趋势（实付 / 退款 / 净营收）</template>
            <DashboardChart :option="revenueChartOption" />
          </el-card>
          <el-card shadow="never">
            <template #header>用户增长与活跃趋势</template>
            <DashboardChart :option="userChartOption" />
          </el-card>
        </div>

        <el-card v-if="mode === 'platform' && platformData" shadow="never" class="rank-card">
          <template #header>授权产品经营排行</template>
          <el-table :data="platformData.products">
            <el-table-column prop="productName" label="产品名称" min-width="140" />
            <el-table-column prop="productKey" label="产品标识" width="130" />
            <el-table-column prop="newUsers" label="新增用户" width="110" />
            <el-table-column prop="totalDau" label="累计日活" width="110" />
            <el-table-column prop="paidOrders" label="付费订单" width="110" />
            <el-table-column label="净营收" min-width="120">
              <template #default="{ row }">{{ formatYuan(row.netAmountCents) }}</template>
            </el-table-column>
          </el-table>
        </el-card>

        <div v-if="mode === 'product' && productData" class="product-bottom-grid">
          <el-card shadow="never">
            <template #header>付费转化漏斗</template>
            <DashboardChart :option="funnelChartOption" height="240px" />
          </el-card>
          <el-card shadow="never">
            <template #header>套餐营收排行 Top 10</template>
            <el-table :data="productData.topPlans" size="small">
              <el-table-column prop="planName" label="套餐名称" min-width="120" />
              <el-table-column prop="paidOrders" label="订单" width="70" />
              <el-table-column label="净营收" width="110">
                <template #default="{ row }">{{ formatYuan(row.netAmountCents) }}</template>
              </el-table-column>
            </el-table>
          </el-card>
          <el-card shadow="never">
            <template #header>推广渠道转化 Top 10</template>
            <el-table :data="productData.topSources" size="small">
              <el-table-column prop="sourceCode" label="渠道码" min-width="110" />
              <el-table-column prop="uniqueDevices" label="访问UV" width="80" />
              <el-table-column prop="paidOrders" label="成交单" width="70" />
              <el-table-column label="实付" width="100">
                <template #default="{ row }">{{ formatYuan(row.paidAmountCents) }}</template>
              </el-table-column>
            </el-table>
          </el-card>
        </div>
      </template>
    </template>
  </section>
</template>

<style scoped>
.page-heading {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-end;
  justify-content: space-between;
  gap: 16px;
  margin-bottom: 20px;
}

.controls {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 10px;
}

.eyebrow,
.metric-label {
  margin: 0 0 8px;
  color: #667085;
  font-size: 13px;
}

h1 {
  margin: 0;
  color: #172033;
  font-size: 24px;
}

.page-heading p:last-child {
  margin: 8px 0 0;
  color: #667085;
}

.summary-grid,
.product-bottom-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 16px;
}

.kpi-grid {
  display: grid;
  grid-template-columns: repeat(6, minmax(0, 1fr));
  gap: 12px;
  margin-bottom: 16px;
}

.charts-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 16px;
  margin-bottom: 16px;
}

.rank-card {
  margin-bottom: 16px;
}

.metric-value {
  margin: 0;
  color: #172033;
  font-size: 20px;
  font-weight: 650;
}

.metric-value.primary {
  color: #2d7ff9;
}
</style>
