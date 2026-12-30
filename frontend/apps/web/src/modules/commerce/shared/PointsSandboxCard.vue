<script setup lang="ts">
import { onMounted, ref } from 'vue';
import type { ClientPointLogItem, ClientPointSummary } from '@project/api-client';
import { webSdk } from '../../../app/api';

const loading = ref(false);
const errorText = ref('');
const summary = ref<ClientPointSummary | null>(null);
const logs = ref<ClientPointLogItem[]>([]);
const total = ref(0);
const page = ref(1);
const pageSize = 10;
const yearFilter = ref<number>(0);
const resolvedYear = ref<number>(new Date().getFullYear());
const prevYearAvailable = ref(false);

/** 加载当前登录用户的实时积分汇总与跨年无缝/指定年份流水。 */
async function loadPoints() {
  loading.value = true;
  errorText.value = '';
  try {
    const [sumRes, logRes] = await Promise.all([
      webSdk.point.getMine(),
      webSdk.point.listMyLogs({
        year: yearFilter.value > 0 ? yearFilter.value : undefined,
        page: page.value,
        pageSize,
      }),
    ]);
    summary.value = sumRes;
    logs.value = logRes.items;
    total.value = logRes.total;
    resolvedYear.value = logRes.resolvedYear;
    prevYearAvailable.value = logRes.prevYearAvailable;
  } catch (err) {
    summary.value = null;
    logs.value = [];
    errorText.value = err instanceof Error ? err.message : '请先登录后查看个人积分';
  } finally {
    loading.value = false;
  }
}

/** 切换年份筛选并回到第 1 页。 */
function handleYearChange(nextYear: number) {
  yearFilter.value = nextYear;
  page.value = 1;
  void loadPoints();
}

/** 翻页查询个人积分流水。 */
function changePage(delta: number) {
  const next = page.value + delta;
  if (next < 1 || (next - 1) * pageSize >= total.value) return;
  page.value = next;
  void loadPoints();
}

onMounted(() => {
  void loadPoints();
});
</script>

<template>
  <div class="card">
    <div class="row-between">
      <h2>5. 我的会员积分与跨年流水</h2>
      <button type="button" class="btn btn-sm" :disabled="loading" @click="loadPoints">
        {{ loading ? '加载中...' : '刷新积分' }}
      </button>
    </div>

    <p v-if="errorText" class="muted">{{ errorText }}</p>

    <div v-if="summary" class="point-grid">
      <div class="point-metric">
        <span class="muted">总可用</span>
        <strong>{{ summary.availableBalance }}</strong>
      </div>
      <div class="point-metric">
        <span class="muted">永久积分</span>
        <strong>{{ summary.permanentBalance }}</strong>
      </div>
      <div class="point-metric">
        <span class="muted">临时积分</span>
        <strong>{{ summary.temporaryBalance }}</strong>
      </div>
      <div class="point-metric">
        <span class="muted">活动积分</span>
        <strong>{{ summary.activityBalance }}</strong>
      </div>
      <div class="point-metric">
        <span class="muted">预冻结中</span>
        <strong>{{ summary.frozenBalance }}</strong>
      </div>
      <div class="point-metric">
        <span class="muted">在途待扣</span>
        <strong>{{ summary.pendingDeduct }}</strong>
      </div>
    </div>

    <p v-if="summary?.nearestExpireAt" class="muted">
      最近到期提醒：{{ summary.nearestExpirePoints }} 积分将于 {{ summary.nearestExpireAt }} 失效
    </p>

    <div v-if="summary" class="row" style="margin: 10px 0">
      <button
        type="button"
        class="btn btn-sm"
        :class="{ 'btn-primary': yearFilter === 0 }"
        @click="handleYearChange(0)"
      >
        近期跨年无缝
      </button>
      <button
        type="button"
        class="btn btn-sm"
        :class="{ 'btn-primary': yearFilter === resolvedYear }"
        @click="handleYearChange(resolvedYear)"
      >
        {{ resolvedYear }} 年
      </button>
      <button
        v-if="prevYearAvailable"
        type="button"
        class="btn btn-sm"
        :class="{ 'btn-primary': yearFilter === resolvedYear - 1 }"
        @click="handleYearChange(resolvedYear - 1)"
      >
        {{ resolvedYear - 1 }} 年
      </button>
    </div>

    <ul v-if="logs.length" class="list">
      <li v-for="item in logs" :key="`${item.year}-${item.id}`" class="list-item">
        <span>
          [{{ item.year }}] {{ item.bizTypeLabel }} · {{ item.pointTypeLabel }}
          <span v-if="item.remark" class="muted">（{{ item.remark }}）</span>
        </span>
        <strong>{{ item.direction === 1 ? '+' : '-' }}{{ item.points }}</strong>
      </li>
    </ul>
    <p v-else-if="summary" class="muted">暂无积分变动记录。</p>

    <div v-if="total > pageSize" class="row" style="margin-top: 8px">
      <button type="button" class="btn btn-sm" :disabled="page <= 1" @click="changePage(-1)">
        上一页
      </button>
      <span class="muted">第 {{ page }} 页 / 共 {{ total }} 条</span>
      <button
        type="button"
        class="btn btn-sm"
        :disabled="page * pageSize >= total"
        @click="changePage(1)"
      >
        下一页
      </button>
    </div>
  </div>
</template>

<style scoped>
.row-between {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.point-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(110px, 1fr));
  gap: 8px;
  margin: 10px 0;
}

.point-metric {
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding: 8px 10px;
  border-radius: 6px;
  background: #f8fafc;
}
</style>
