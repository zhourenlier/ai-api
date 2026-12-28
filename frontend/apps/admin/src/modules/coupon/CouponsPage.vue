<script setup lang="ts">
import RequestErrorAlert from '../../shared/RequestErrorAlert.vue';
import { formatCouponDiscount, useCouponsPage } from './useCouponsPage';

const {
  session,
  productStore,
  activeTab,
  loading,
  error,
  keyword,
  coupons,
  couponsTotal,
  couponsPage,
  userCoupons,
  userCouponsTotal,
  userCouponsPage,
  filterUserId,
  usages,
  usagesTotal,
  usagesPage,
  filterOrderNo,
  dialogVisible,
  editingId,
  submitting,
  form,
  grantDialogVisible,
  grantTargetCoupon,
  grantUserId,
  granting,
  loadCurrentTab,
  openCreateDialog,
  openEditDialog,
  submitForm,
  handleDelete,
  openGrantDialog,
  submitGrant,
  handleRevokeUserCoupon,
} = useCouponsPage();

const USER_COUPON_STATUS_LABELS: Record<number, string> = {
  0: '未使用',
  1: '订单锁定',
  2: '已核销',
  3: '已失效',
};
</script>

<template>
  <section class="page-panel">
    <div class="toolbar">
      <h2>优惠券管理</h2>
      <div class="actions">
        <el-button
          v-if="session.hasPermissions(['product.coupon.create'])"
          type="success"
          :disabled="!productStore.currentProductKey"
          @click="openCreateDialog"
        >
          新增优惠券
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

    <el-tabs v-model="activeTab">
      <el-tab-pane label="优惠券模板" name="templates">
        <div class="filter-bar">
          <el-input
            v-model="keyword"
            clearable
            placeholder="名称 / 编码"
            style="width: 220px"
            @keyup.enter="loadCurrentTab"
          />
          <el-button type="primary" @click="loadCurrentTab">查询</el-button>
        </div>
        <el-table v-loading="loading" :data="coupons" border>
          <el-table-column prop="id" label="ID" width="70" />
          <el-table-column label="优惠券" min-width="200">
            <template #default="{ row }">
              <div>
                <strong>{{ row.name }}</strong>
                <el-tag
                  size="small"
                  :type="row.isPublic ? 'success' : 'info'"
                  style="margin-left: 6px"
                >
                  {{ row.isPublic ? '公开领券' : '口令隐藏' }}
                </el-tag>
              </div>
              <div class="meta-text">编码：{{ row.code }}</div>
            </template>
          </el-table-column>
          <el-table-column label="减免规则" min-width="180">
            <template #default="{ row }">
              <div>{{ formatCouponDiscount(row.discountType, row.discountValue) }}</div>
              <div class="meta-text">
                门槛：{{
                  row.minAmountCents > 0 ? `满 ¥${(row.minAmountCents / 100).toFixed(2)}` : '无门槛'
                }}
              </div>
            </template>
          </el-table-column>
          <el-table-column label="领取 / 使用统计" width="180">
            <template #default="{ row }">
              <div>领取：{{ row.claimedCount }} 张 / {{ row.claimedUserCount }} 人</div>
              <div class="meta-text">已用：{{ row.usedCount }} 张 / {{ row.usedUserCount }} 人</div>
            </template>
          </el-table-column>
          <el-table-column label="状态" width="90">
            <template #default="{ row }">
              <el-tag :type="row.status === 1 ? 'success' : 'info'" size="small">
                {{ row.status === 1 ? '启用' : '停用' }}
              </el-tag>
            </template>
          </el-table-column>
          <el-table-column label="操作" width="230" fixed="right">
            <template #default="{ row }">
              <el-button
                v-if="session.hasPermissions(['product.coupon.grant'])"
                size="small"
                type="success"
                plain
                @click="openGrantDialog(row)"
              >
                派发
              </el-button>
              <el-button
                v-if="session.hasPermissions(['product.coupon.update'])"
                size="small"
                type="primary"
                plain
                @click="openEditDialog(row)"
              >
                编辑
              </el-button>
              <el-button
                v-if="session.hasPermissions(['product.coupon.delete'])"
                size="small"
                type="danger"
                plain
                @click="handleDelete(row)"
              >
                删除
              </el-button>
            </template>
          </el-table-column>
        </el-table>
        <div class="pagination">
          <el-pagination
            v-model:current-page="couponsPage"
            :page-size="20"
            layout="total, prev, pager, next"
            :total="couponsTotal"
            @current-change="loadCurrentTab"
          />
        </div>
      </el-tab-pane>

      <el-tab-pane label="用户持券明细" name="userCoupons">
        <div class="filter-bar">
          <el-input
            v-model="filterUserId"
            clearable
            placeholder="按用户 ID 筛选"
            style="width: 180px"
          />
          <el-button type="primary" @click="loadCurrentTab">查询</el-button>
        </div>
        <el-table v-loading="loading" :data="userCoupons" border>
          <el-table-column prop="id" label="ID" width="70" />
          <el-table-column prop="userId" label="用户 ID" width="90" />
          <el-table-column prop="couponName" label="优惠券名称" min-width="160" />
          <el-table-column prop="couponCode" label="编码" width="140" />
          <el-table-column label="状态" width="100">
            <template #default="{ row }">
              <el-tag size="small">{{
                USER_COUPON_STATUS_LABELS[row.status] ?? row.status
              }}</el-tag>
            </template>
          </el-table-column>
          <el-table-column prop="orderNo" label="关联订单号" min-width="170" />
          <el-table-column prop="expireAt" label="到期时间" width="180" />
          <el-table-column label="操作" width="110" fixed="right">
            <template #default="{ row }">
              <el-button
                v-if="row.status === 0 && session.hasPermissions(['product.coupon.update'])"
                size="small"
                type="danger"
                plain
                @click="handleRevokeUserCoupon(row)"
              >
                作废
              </el-button>
            </template>
          </el-table-column>
        </el-table>
        <div class="pagination">
          <el-pagination
            v-model:current-page="userCouponsPage"
            :page-size="20"
            layout="total, prev, pager, next"
            :total="userCouponsTotal"
            @current-change="loadCurrentTab"
          />
        </div>
      </el-tab-pane>

      <el-tab-pane label="核销与退回记录" name="usages">
        <div class="filter-bar">
          <el-input
            v-model="filterOrderNo"
            clearable
            placeholder="按订单号筛选"
            style="width: 220px"
          />
          <el-button type="primary" @click="loadCurrentTab">查询</el-button>
        </div>
        <el-table v-loading="loading" :data="usages" border>
          <el-table-column prop="id" label="ID" width="70" />
          <el-table-column prop="orderNo" label="订单号" min-width="180" />
          <el-table-column prop="userId" label="用户 ID" width="90" />
          <el-table-column prop="couponName" label="优惠券" min-width="150" />
          <el-table-column label="减免金额" width="120">
            <template #default="{ row }">¥{{ (row.discountCents / 100).toFixed(2) }}</template>
          </el-table-column>
          <el-table-column label="状态" width="110">
            <template #default="{ row }">
              <el-tag :type="row.status === 1 ? 'success' : 'warning'" size="small">
                {{ row.status === 1 ? '已核销' : '已原路退回' }}
              </el-tag>
            </template>
          </el-table-column>
          <el-table-column prop="usedAt" label="核销时间" width="180" />
          <el-table-column prop="refundedAt" label="退回时间" width="180" />
        </el-table>
        <div class="pagination">
          <el-pagination
            v-model:current-page="usagesPage"
            :page-size="20"
            layout="total, prev, pager, next"
            :total="usagesTotal"
            @current-change="loadCurrentTab"
          />
        </div>
      </el-tab-pane>
    </el-tabs>

    <el-dialog
      v-model="dialogVisible"
      :title="editingId === null ? '新增优惠券' : '编辑优惠券'"
      width="640px"
    >
      <el-form label-width="110px">
        <el-form-item label="券编码/口令" required>
          <el-input v-model="form.code" placeholder="如 FREE100" />
        </el-form-item>
        <el-form-item label="券名称" required>
          <el-input v-model="form.name" placeholder="如 全额立减体验券" />
        </el-form-item>
        <el-form-item label="公开领券">
          <el-switch v-model="form.isPublic" active-text="公开可见" inactive-text="仅口令兑换" />
        </el-form-item>
        <el-form-item label="优惠类型">
          <el-radio-group v-model="form.discountType">
            <el-radio :value="1">固定减免（分）</el-radio>
            <el-radio :value="2">百分比折扣（1~100%）</el-radio>
          </el-radio-group>
        </el-form-item>
        <el-form-item :label="form.discountType === 1 ? '减免金额(分)' : '减免比例(%)'">
          <el-input-number
            v-model="form.discountValue"
            :min="1"
            :max="form.discountType === 2 ? 100 : 99999999"
          />
        </el-form-item>
        <el-form-item label="最低门槛(分)">
          <el-input-number v-model="form.minAmountCents" :min="0" />
        </el-form-item>
        <el-form-item label="有效期模式">
          <el-radio-group v-model="form.expireType">
            <el-radio :value="1">领取后 N 天有效</el-radio>
            <el-radio :value="2">固定截止日期</el-radio>
          </el-radio-group>
        </el-form-item>
        <el-form-item v-if="form.expireType === 1" label="有效天数">
          <el-input-number v-model="form.expireDays" :min="1" />
        </el-form-item>
        <el-form-item v-else label="截止时间(ISO)">
          <el-input v-model="form.expireAt" placeholder="2027-12-31T23:59:59Z" />
        </el-form-item>
        <el-form-item label="总数量 / 每人限领">
          <el-input-number v-model="form.totalCount" :min="0" style="margin-right: 12px" />
          <el-input-number v-model="form.perUserLimit" :min="0" />
        </el-form-item>
        <el-form-item label="启用状态">
          <el-switch v-model="form.status" :active-value="1" :inactive-value="0" />
        </el-form-item>
        <el-form-item label="备注">
          <el-input v-model="form.remark" type="textarea" :rows="2" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="submitting" @click="submitForm">保存</el-button>
      </template>
    </el-dialog>

    <el-dialog v-model="grantDialogVisible" title="定向派发优惠券" width="420px">
      <el-form label-width="96px">
        <el-form-item label="优惠券"
          >{{ grantTargetCoupon?.name }}（{{ grantTargetCoupon?.code }}）</el-form-item
        >
        <el-form-item label="目标用户 ID" required>
          <el-input-number v-model="grantUserId" :min="1" style="width: 100%" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="grantDialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="granting" @click="submitGrant">确认派发</el-button>
      </template>
    </el-dialog>
  </section>
</template>

<style scoped>
.toolbar,
.filter-bar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 14px;
}
.filter-bar {
  justify-content: flex-start;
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
</style>
