<script setup lang="ts">
import { onMounted, ref, watch } from 'vue';
import type {
  DeviceOsType,
  Source,
  SourceDailyStatItem,
  SourceEventLogItem,
  SourceEventType,
} from '@project/api-client';
import { useAdminApi } from '../../app/services';
import RequestErrorAlert from '../../shared/RequestErrorAlert.vue';
import { useAdminProductStore } from '../product/product-store';
import {
  DEVICE_OS_OPTIONS,
  SOURCE_EVENT_OPTIONS,
  formatDeviceOs,
  formatSourceEventType,
} from './event-types';

const api = useAdminApi();
const productStore = useAdminProductStore();

const activeTab = ref<'daily' | 'logs'>('daily');
const sources = ref<Source[]>([]);
const dailyItems = ref<SourceDailyStatItem[]>([]);
const logItems = ref<SourceEventLogItem[]>([]);
const logNextCursor = ref(0);
const logHasMore = ref(false);
const loading = ref(false);
const loadingMore = ref(false);
const error = ref<unknown>(null);

const startDate = ref('');
const endDate = ref('');
const selectedSourceId = ref<number | undefined>(undefined);
const selectedEventType = ref<SourceEventType | undefined>(undefined);
const selectedOs = ref<DeviceOsType | undefined>(undefined);
const deviceCodeFilter = ref('');

/** 构造默认的近 7 天 RFC3339 查询区间，满足无设备码时不超过 31 天的安全约束。 */
function buildDefaultLogRange(): { startAt: string; endAt: string } {
  const end = new Date();
  const start = new Date(end.getTime() - 7 * 24 * 60 * 60 * 1000);
  return { startAt: start.toISOString(), endAt: end.toISOString() };
}

/** 加载当前产品的渠道下拉选项用于统计筛选。 */
async function loadSourceOptions() {
  if (!productStore.currentProductKey) {
    sources.value = [];
    return;
  }
  try {
    const res = await api.listSources({ page: 1, pageSize: 100 });
    sources.value = res.items;
  } catch {
    sources.value = [];
  }
}

/** 按日期、渠道与事件类型查询每日推广闭环 PV/UV 汇总。 */
async function loadDailyStats() {
  if (!productStore.currentProductKey) {
    dailyItems.value = [];
    return;
  }
  loading.value = true;
  error.value = null;
  try {
    dailyItems.value = await api.listSourceDailyStats({
      startDate: startDate.value.trim() || undefined,
      endDate: endDate.value.trim() || undefined,
      sourceId: selectedSourceId.value,
      eventType: selectedEventType.value,
    });
  } catch (err) {
    error.value = err;
  } finally {
    loading.value = false;
  }
}

/** 按游标分页查询设备事件明细日志；append=true 时追加下一页数据。 */
async function loadEventLogs(append = false) {
  if (!productStore.currentProductKey) {
    logItems.value = [];
    logNextCursor.value = 0;
    logHasMore.value = false;
    return;
  }
  if (append) {
    loadingMore.value = true;
  } else {
    loading.value = true;
  }
  error.value = null;
  try {
    const deviceCode = deviceCodeFilter.value.trim() || undefined;
    const range = deviceCode ? {} : buildDefaultLogRange();
    const res = await api.listSourceEventLogs({
      cursor: append && logNextCursor.value > 0 ? logNextCursor.value : undefined,
      limit: 20,
      deviceCode,
      sourceId: selectedSourceId.value,
      eventType: selectedEventType.value,
      os: selectedOs.value,
      ...range,
    });
    logItems.value = append ? [...logItems.value, ...res.items] : res.items;
    logNextCursor.value = res.nextCursor;
    logHasMore.value = res.hasMore;
  } catch (err) {
    error.value = err;
  } finally {
    loading.value = false;
    loadingMore.value = false;
  }
}

/** 根据当前激活的标签页执行对应数据查询。 */
async function refreshCurrentTab() {
  if (activeTab.value === 'daily') {
    await loadDailyStats();
  } else {
    await loadEventLogs(false);
  }
}

watch(
  () => productStore.currentProductKey,
  async () => {
    logNextCursor.value = 0;
    logHasMore.value = false;
    await loadSourceOptions();
    await refreshCurrentTab();
  },
);

watch(activeTab, () => {
  void refreshCurrentTab();
});

onMounted(async () => {
  await loadSourceOptions();
  await refreshCurrentTab();
});
</script>

<template>
  <section class="page-panel">
    <div class="toolbar">
      <h2>事件统计与设备轨迹</h2>
      <div class="actions">
        <el-select v-model="selectedSourceId" clearable placeholder="全部渠道" style="width: 150px">
          <el-option v-for="src in sources" :key="src.id" :label="src.name" :value="src.id" />
        </el-select>
        <el-select
          v-model="selectedEventType"
          clearable
          placeholder="全部事件"
          style="width: 150px"
        >
          <el-option
            v-for="opt in SOURCE_EVENT_OPTIONS"
            :key="opt.value"
            :label="opt.label"
            :value="opt.value"
          />
        </el-select>
        <el-select
          v-if="activeTab === 'logs'"
          v-model="selectedOs"
          clearable
          placeholder="全部平台"
          style="width: 150px"
        >
          <el-option
            v-for="opt in DEVICE_OS_OPTIONS"
            :key="opt.value"
            :label="opt.label"
            :value="opt.value"
          />
        </el-select>
        <el-input
          v-if="activeTab === 'daily'"
          v-model="startDate"
          clearable
          placeholder="开始日期 YYYY-MM-DD"
          style="width: 170px"
        />
        <el-input
          v-if="activeTab === 'daily'"
          v-model="endDate"
          clearable
          placeholder="结束日期 YYYY-MM-DD"
          style="width: 170px"
        />
        <el-input
          v-if="activeTab === 'logs'"
          v-model="deviceCodeFilter"
          clearable
          placeholder="按设备码 deviceCode 精确查询"
          style="width: 240px"
          @keyup.enter="loadEventLogs(false)"
        />
        <el-button type="primary" @click="refreshCurrentTab">查询</el-button>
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
    <el-tabs v-model="activeTab">
      <el-tab-pane label="每日渠道事件汇总" name="daily">
        <el-table v-loading="loading" :data="dailyItems" border>
          <el-table-column prop="statDate" label="统计日期" width="130" />
          <el-table-column prop="sourceName" label="推广渠道" min-width="150" />
          <el-table-column label="事件类型" min-width="150">
            <template #default="{ row }">
              {{ formatSourceEventType(row.eventType) }}
            </template>
          </el-table-column>
          <el-table-column prop="totalCount" label="总次数 (PV)" width="130" />
          <el-table-column prop="uniqueDeviceCount" label="去重设备数 (UV)" width="150" />
          <el-table-column prop="updatedAt" label="更新时间" min-width="190" />
        </el-table>
      </el-tab-pane>
      <el-tab-pane label="设备事件明细日志" name="logs">
        <el-table v-loading="loading" :data="logItems" border>
          <el-table-column prop="id" label="ID" width="90" />
          <el-table-column prop="deviceCode" label="设备码" min-width="200" />
          <el-table-column prop="sourceName" label="归属渠道" min-width="140" />
          <el-table-column label="事件类型" min-width="140">
            <template #default="{ row }">
              {{ formatSourceEventType(row.eventType) }}
            </template>
          </el-table-column>
          <el-table-column label="设备平台" width="140">
            <template #default="{ row }">
              {{ formatDeviceOs(row.os) }}
            </template>
          </el-table-column>
          <el-table-column prop="createdAt" label="上报时间" min-width="190" />
        </el-table>
        <div v-if="logHasMore" class="load-more">
          <el-button :loading="loadingMore" @click="loadEventLogs(true)">加载更多</el-button>
        </div>
      </el-tab-pane>
    </el-tabs>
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

.load-more {
  display: flex;
  justify-content: center;
  margin-top: 16px;
}
</style>
