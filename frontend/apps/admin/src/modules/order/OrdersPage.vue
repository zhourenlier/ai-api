<script setup lang="ts">
import RequestErrorAlert from '../../shared/RequestErrorAlert.vue';
import { formatCents, useOrdersPage } from './useOrdersPage';

const {
  session,
  productStore,
  activeTab,
  loading,
  error,
  filterOrderNo,
  filterChannelOutTradeNo,
  filterPayMchId,
  filterOnlyDuplicate,
  orders,
  ordersTotal,
  ordersPage,
  detailDrawerVisible,
  detailOrder,
  tempOrders,
  tempOrdersTotal,
  tempOrdersPage,
  refunds,
  refundsTotal,
  refundsPage,
  callbacks,
  callbacksTotal,
  callbacksPage,
  callbackSettingForm,
  savingCallbackSetting,
  loadCurrentTab,
  openOrderDetail,
  jumpToOrderNo,
  handleRefund,
  handleRetryFulfill,
  handleSyncTempOrderPay,
  saveCallbackSetting,
  handleRetryCallback,
} = useOrdersPage();

const FULFILL_LABELS: Record<number, string> = {
  1: '待履约',
  2: '已履约',
  3: '已回收',
  4: '履约失败',
};

const CALLBACK_STATUS_LABELS: Record<number, string> = {
  0: '待发送',
  1: '成功',
  2: '重试中',
  3: '失败',
};
</script>

<template>
  <section class="page-panel">
    <div class="toolbar">
      <h2>订单与回调管理</h2>
      <div class="filter-bar">
        <el-input
          v-model="filterOrderNo"
          clearable
          placeholder="按主订单号筛选"
          style="width: 210px"
          @keyup.enter="loadCurrentTab"
        />
        <el-input
          v-if="activeTab === 'orders'"
          v-model="filterChannelOutTradeNo"
          clearable
          placeholder="按实付商户订单号 (含 W1)"
          style="width: 210px"
          @keyup.enter="loadCurrentTab"
        />
        <el-input
          v-if="activeTab === 'orders'"
          v-model="filterPayMchId"
          clearable
          placeholder="按收款商户号"
          style="width: 160px"
          @keyup.enter="loadCurrentTab"
        />
        <el-checkbox
          v-if="activeTab === 'orders'"
          v-model="filterOnlyDuplicate"
          @change="loadCurrentTab"
        >
          仅重复付款
        </el-checkbox>
        <el-button type="primary" @click="loadCurrentTab">查询</el-button>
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
      <el-tab-pane label="正式订单" name="orders">
        <el-table v-loading="loading" :data="orders" border>
          <el-table-column label="订单号" min-width="210">
            <template #default="{ row }">
              <div>{{ row.orderNo }}</div>
              <el-tag v-if="row.duplicateOfOrderNo" size="small" type="danger">重复付款</el-tag>
            </template>
          </el-table-column>
          <el-table-column prop="userId" label="用户 ID" width="85" />
          <el-table-column label="套餐" min-width="170">
            <template #default="{ row }">
              <div>{{ row.planName }}</div>
              <el-tag v-if="row.isCustomPrice" size="small" type="warning">子系统改价</el-tag>
            </template>
          </el-table-column>
          <el-table-column label="金额（原/减/实付）" min-width="180">
            <template #default="{ row }">
              <div>
                实付：<strong>{{ formatCents(row.paidCents, row.currency) }}</strong>
              </div>
              <div class="meta-text">
                原价 {{ formatCents(row.orderAmountCents, row.currency) }} / 减免
                {{ formatCents(row.discountCents, row.currency) }}
              </div>
            </template>
          </el-table-column>
          <el-table-column label="支付 / 履约" width="150">
            <template #default="{ row }">
              <el-tag :type="row.payStatus === 1 ? 'success' : 'warning'" size="small">
                {{ row.payStatus === 1 ? '已支付' : '已退款' }}
              </el-tag>
              <el-tag size="small" style="margin-left: 4px">
                {{ FULFILL_LABELS[row.fulfillStatus] ?? row.fulfillStatus }}
              </el-tag>
            </template>
          </el-table-column>
          <el-table-column prop="paidAt" label="支付时间" width="175" />
          <el-table-column label="操作" width="230" fixed="right">
            <template #default="{ row }">
              <el-button size="small" plain @click="openOrderDetail(row)">详情</el-button>
              <el-button
                v-if="
                  row.payStatus === 1 &&
                  (row.fulfillStatus === 1 || row.fulfillStatus === 4) &&
                  session.hasPermissions(['product.order.refund'])
                "
                size="small"
                type="warning"
                plain
                @click="handleRetryFulfill(row)"
              >
                重推履约
              </el-button>
              <el-button
                v-if="
                  row.payStatus === 1 &&
                  row.fulfillStatus === 2 &&
                  session.hasPermissions(['product.order.refund'])
                "
                size="small"
                type="danger"
                plain
                @click="handleRefund(row)"
              >
                退款
              </el-button>
            </template>
          </el-table-column>
        </el-table>
        <div class="pagination">
          <el-pagination
            v-model:current-page="ordersPage"
            :page-size="20"
            layout="total, prev, pager, next"
            :total="ordersTotal"
            @current-change="loadCurrentTab"
          />
        </div>
      </el-tab-pane>

      <el-tab-pane label="未支付临时单（3天自动清理）" name="tempOrders">
        <el-table v-loading="loading" :data="tempOrders" border>
          <el-table-column prop="orderNo" label="临时单号" min-width="190" />
          <el-table-column prop="userId" label="用户 ID" width="90" />
          <el-table-column prop="planName" label="套餐" min-width="160" />
          <el-table-column label="应付金额" width="130">
            <template #default="{ row }">{{
              formatCents(row.payableCents, row.currency)
            }}</template>
          </el-table-column>
          <el-table-column prop="userCouponId" label="锁券 ID" width="95" />
          <el-table-column prop="expireAt" label="过期清理时间" width="180" />
          <el-table-column prop="createdAt" label="创建时间" width="180" />
          <el-table-column label="操作" width="130" fixed="right">
            <template #default="{ row }">
              <el-button
                v-if="session.hasPermissions(['product.order.refund'])"
                size="small"
                type="primary"
                plain
                @click="handleSyncTempOrderPay(row)"
              >
                同步支付状态
              </el-button>
            </template>
          </el-table-column>
        </el-table>
        <div class="pagination">
          <el-pagination
            v-model:current-page="tempOrdersPage"
            :page-size="20"
            layout="total, prev, pager, next"
            :total="tempOrdersTotal"
            @current-change="loadCurrentTab"
          />
        </div>
      </el-tab-pane>

      <el-tab-pane label="退款记录" name="refunds">
        <el-table v-loading="loading" :data="refunds" border>
          <el-table-column prop="refundNo" label="退款单号" min-width="190" />
          <el-table-column prop="orderNo" label="原订单号" min-width="180" />
          <el-table-column prop="userId" label="用户 ID" width="85" />
          <el-table-column label="退款金额" width="120">
            <template #default="{ row }">{{ formatCents(row.refundCents) }}</template>
          </el-table-column>
          <el-table-column prop="reason" label="退款原因" min-width="160" />
          <el-table-column label="状态" width="100">
            <template #default="{ row }">
              <el-tag :type="row.status === 2 ? 'success' : 'warning'" size="small">
                {{ row.status === 2 ? '已完成' : '处理中' }}
              </el-tag>
            </template>
          </el-table-column>
          <el-table-column prop="createdAt" label="发起时间" width="180" />
        </el-table>
        <div class="pagination">
          <el-pagination
            v-model:current-page="refundsPage"
            :page-size="20"
            layout="total, prev, pager, next"
            :total="refundsTotal"
            @current-change="loadCurrentTab"
          />
        </div>
      </el-tab-pane>

      <el-tab-pane
        v-if="session.hasPermissions(['product.order.callback'])"
        label="全局回调配置与监控"
        name="callbacks"
      >
        <el-card shadow="never" style="margin-bottom: 16px">
          <el-form :inline="true" label-width="100px">
            <el-form-item label="启用全局回调">
              <el-switch v-model="callbackSettingForm.enabled" />
            </el-form-item>
            <el-form-item label="统一回调地址">
              <el-input
                v-model="callbackSettingForm.notifyUrl"
                placeholder="https://biz.example.com/pay/callback"
                style="width: 320px"
              />
            </el-form-item>
            <el-form-item label="HMAC 密钥">
              <el-input
                v-model="callbackSettingForm.signSecret"
                :placeholder="
                  callbackSettingForm.hasSignSecret
                    ? '已配置（留空或掩码不修改）'
                    : '可选：填写签名密钥'
                "
                style="width: 240px"
              />
            </el-form-item>
            <el-form-item>
              <el-button
                type="primary"
                :loading="savingCallbackSetting"
                @click="saveCallbackSetting"
              >
                保存配置
              </el-button>
            </el-form-item>
          </el-form>
        </el-card>

        <el-table v-loading="loading" :data="callbacks" border>
          <el-table-column prop="id" label="ID" width="70" />
          <el-table-column prop="orderNo" label="订单号" min-width="180" />
          <el-table-column label="事件" width="100">
            <template #default="{ row }">
              <el-tag size="small">{{ row.eventType === 1 ? '支付成功' : '退款成功' }}</el-tag>
            </template>
          </el-table-column>
          <el-table-column
            prop="notifyUrl"
            label="回调地址"
            min-width="200"
            show-overflow-tooltip
          />
          <el-table-column label="状态 / 失败次数" width="140">
            <template #default="{ row }">
              <el-tag
                :type="row.status === 1 ? 'success' : row.status === 3 ? 'danger' : 'warning'"
                size="small"
              >
                {{ CALLBACK_STATUS_LABELS[row.status] ?? row.status }}
              </el-tag>
              <span class="meta-text" style="margin-left: 6px"
                >{{ row.failCount }}/{{ row.maxRetries }}</span
              >
            </template>
          </el-table-column>
          <el-table-column prop="lastHttpCode" label="HTTP" width="76" />
          <el-table-column
            prop="lastError"
            label="最后错误"
            min-width="180"
            show-overflow-tooltip
          />
          <el-table-column label="操作" width="100" fixed="right">
            <template #default="{ row }">
              <el-button
                v-if="row.status !== 1"
                size="small"
                type="primary"
                plain
                @click="handleRetryCallback(row)"
              >
                重推
              </el-button>
            </template>
          </el-table-column>
        </el-table>
        <div class="pagination">
          <el-pagination
            v-model:current-page="callbacksPage"
            :page-size="20"
            layout="total, prev, pager, next"
            :total="callbacksTotal"
            @current-change="loadCurrentTab"
          />
        </div>
      </el-tab-pane>
    </el-tabs>

    <el-drawer v-model="detailDrawerVisible" title="订单完整详情" size="560px">
      <template v-if="detailOrder">
        <el-descriptions :column="1" border size="small">
          <el-descriptions-item label="订单号">{{ detailOrder.orderNo }}</el-descriptions-item>
          <el-descriptions-item v-if="detailOrder.duplicateOfOrderNo" label="重复付款来源单">
            <el-button
              link
              type="primary"
              @click="jumpToOrderNo(detailOrder.duplicateOfOrderNo)"
            >
              {{ detailOrder.duplicateOfOrderNo }}
            </el-button>
          </el-descriptions-item>
          <el-descriptions-item
            v-if="detailOrder.derivedOrderNos && detailOrder.derivedOrderNos.length > 0"
            label="衍生重复付款单"
          >
            <el-button
              v-for="no in detailOrder.derivedOrderNos"
              :key="no"
              link
              type="danger"
              @click="jumpToOrderNo(no)"
            >
              {{ no }}
            </el-button>
          </el-descriptions-item>
          <el-descriptions-item label="收款商户号 / 实付商户单号">
            {{ detailOrder.payMchId || '-' }} / {{ detailOrder.channelOutTradeNo || '-' }}
          </el-descriptions-item>
          <el-descriptions-item label="渠道交易流水号">
            {{ detailOrder.channelTradeNo || '-' }}
          </el-descriptions-item>
          <el-descriptions-item label="外部单号 / 子系统">
            {{ detailOrder.bizOrderNo || '-' }} / {{ detailOrder.sourceClient || '-' }}
          </el-descriptions-item>
          <el-descriptions-item label="用户 / 套餐">
            #{{ detailOrder.userId }} · {{ detailOrder.planName }} (#{{ detailOrder.planId }})
          </el-descriptions-item>
          <el-descriptions-item label="实付 / 原价 / 减免">
            {{ formatCents(detailOrder.paidCents, detailOrder.currency) }} /
            {{ formatCents(detailOrder.orderAmountCents, detailOrder.currency) }} /
            {{ formatCents(detailOrder.discountCents, detailOrder.currency) }}
          </el-descriptions-item>
          <el-descriptions-item label="归因冷数据 (order_extras)">
            <pre class="json-box">{{ JSON.stringify(detailOrder.extra ?? {}, null, 2) }}</pre>
          </el-descriptions-item>
          <el-descriptions-item label="扩展数据集 (orders.params)">
            <pre class="json-box">{{ JSON.stringify(detailOrder.params ?? {}, null, 2) }}</pre>
          </el-descriptions-item>
        </el-descriptions>
      </template>
    </el-drawer>
  </section>
</template>

<style scoped>
.toolbar,
.filter-bar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 10px;
}
.toolbar {
  justify-content: space-between;
  margin-bottom: 14px;
}
.meta-text {
  color: #667085;
  font-size: 12px;
}
.pagination {
  display: flex;
  justify-content: flex-end;
  margin-top: 16px;
}
.json-box {
  margin: 0;
  max-height: 220px;
  overflow: auto;
  font-size: 12px;
  background: #f8fafc;
  padding: 8px;
  border-radius: 4px;
}
</style>
