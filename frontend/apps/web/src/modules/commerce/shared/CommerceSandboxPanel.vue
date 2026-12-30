<script setup lang="ts">
import PointsSandboxCard from './PointsSandboxCard.vue';
import { formatYuan, useCommerceSandbox } from './useCommerceSandbox';

const {
  loading,
  notice,
  errorText,
  plans,
  publicCoupons,
  myCoupons,
  membership,
  myOrders,
  redeemCode,
  selectedPlanId,
  selectedUserCouponId,
  previewResult,
  activeTempOrder,
  refreshAll,
  handleClaim,
  handleRedeem,
  handlePreview,
  handleCreateOrder,
  handlePayByCoupon,
} = useCommerceSandbox();
</script>

<template>
  <section class="commerce-sandbox">
    <header class="sandbox-header">
      <div>
        <h1>优惠券 · 会员 · 0元免付联调沙盒</h1>
        <p class="muted">全链路经私有 @project/api-client (webSdk) 调用后端接口。</p>
      </div>
      <button type="button" class="btn" :disabled="loading" @click="refreshAll">
        {{ loading ? '刷新中...' : '刷新数据' }}
      </button>
    </header>

    <p v-if="notice" class="banner banner-ok">{{ notice }}</p>
    <p v-if="errorText" class="banner banner-err">{{ errorText }}</p>

    <div class="card">
      <h2>1. 我的实时会员状态</h2>
      <p v-if="membership">
        状态：<strong>{{ membership.isMember ? '有效会员' : '非会员' }}</strong> ·
        {{ membership.status === 1 ? '永久会员 (status=1)' : '定期/默认 (status=0)' }} · 版本：{{
          membership.version
        }}
        <span v-if="membership.expireAt"> · 总到期：{{ membership.expireAt }}</span>
      </p>
      <p v-else class="muted">请先在首页登录后查看个人会员状态、领券并下单。</p>
    </div>

    <div class="card">
      <h2>2. 公开领券 &amp; 口令兑券</h2>
      <div class="row">
        <input v-model="redeemCode" class="input" placeholder="输入优惠券兑换码（支持隐藏券）" />
        <button type="button" class="btn" @click="handleRedeem">兑换</button>
      </div>
      <ul v-if="publicCoupons.length" class="list">
        <li v-for="c in publicCoupons" :key="c.id" class="list-item">
          <span>{{ c.name }}（{{ c.code }}）</span>
          <button type="button" class="btn btn-sm" @click="handleClaim(c.id)">领取</button>
        </li>
      </ul>
      <p v-else class="muted">当前产品暂无公开可领优惠券。</p>
    </div>

    <div class="card">
      <h2>3. 单套餐试算 → 创建临时单 → 优惠券/0元免付</h2>
      <div class="row">
        <select v-model.number="selectedPlanId" class="input">
          <option :value="0">请选择会员套餐</option>
          <option v-for="p in plans" :key="p.id" :value="p.id">
            {{ p.name }}（{{ formatYuan(p.priceCents) }}）
          </option>
        </select>
        <select v-model.number="selectedUserCouponId" class="input">
          <option :value="0">不使用优惠券</option>
          <option v-for="uc in myCoupons" :key="uc.id" :value="uc.id" :disabled="uc.status !== 0">
            #{{ uc.id }} {{ uc.couponName }}（状态 {{ uc.status }}）
          </option>
        </select>
        <button type="button" class="btn" @click="handlePreview">试算价格</button>
        <button type="button" class="btn" @click="handleCreateOrder">创建临时单</button>
      </div>
      <p v-if="previewResult" class="muted">
        试算结果：原价 {{ formatYuan(previewResult.orderAmountCents) }}，减免
        {{ formatYuan(previewResult.discountCents) }}，应付
        <strong>{{ formatYuan(previewResult.payableCents) }}</strong>
        （{{ previewResult.canFreePay ? '满足 0 元免付条件' : '需补差价' }}）
      </p>
      <div v-if="activeTempOrder" class="row" style="margin-top: 8px">
        <span>
          当前订单：<strong>{{ activeTempOrder.orderNo }}</strong> （{{
            activeTempOrder.isTemp ? '临时单' : '正式单'
          }}
          · 应付 {{ formatYuan(activeTempOrder.payableCents) }}）
        </span>
        <button
          v-if="activeTempOrder.isTemp && activeTempOrder.payableCents === 0"
          type="button"
          class="btn btn-primary"
          @click="handlePayByCoupon"
        >
          立即优惠券/0元免付
        </button>
        <a
          v-if="activeTempOrder.isTemp && activeTempOrder.checkoutUrl"
          :href="activeTempOrder.checkoutUrl"
          target="_blank"
          rel="noopener"
          class="btn btn-primary"
          style="text-decoration: none"
        >
          打开统一公共收银台
        </a>
      </div>
    </div>

    <div class="card">
      <h2>4. 我的正式订单（{{ myOrders.length }}）</h2>
      <ul v-if="myOrders.length" class="list">
        <li v-for="o in myOrders" :key="o.orderNo" class="list-item">
          <span>{{ o.orderNo }} · {{ o.planName }} · 实付 {{ formatYuan(o.paidCents) }}</span>
          <span class="muted"> 支付态 {{ o.payStatus }} / 履约态 {{ o.fulfillStatus }} </span>
        </li>
      </ul>
      <p v-else class="muted">暂无已支付正式订单。</p>
    </div>

    <PointsSandboxCard />
  </section>
</template>

<style scoped>
.commerce-sandbox {
  display: grid;
  gap: 16px;
  max-width: 960px;
  margin: 0 auto;
  padding: 16px;
}
.sandbox-header {
  display: flex;
  flex-wrap: wrap;
  justify-content: space-between;
  align-items: center;
  gap: 12px;
}
.card {
  border: 1px solid #e2e8f0;
  border-radius: 8px;
  padding: 16px;
  background: #ffffff;
}
.row {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  align-items: center;
}
.input {
  padding: 6px 10px;
  border: 1px solid #cbd5e1;
  border-radius: 6px;
}
.btn {
  padding: 6px 12px;
  border: 1px solid #cbd5e1;
  border-radius: 6px;
  background: #f8fafc;
  cursor: pointer;
}
.btn-primary {
  background: #2563eb;
  border-color: #2563eb;
  color: #ffffff;
}
.list {
  list-style: none;
  padding: 0;
  margin: 10px 0 0;
  display: grid;
  gap: 8px;
}
.list-item {
  display: flex;
  justify-content: space-between;
  align-items: center;
  padding: 8px;
  border-radius: 6px;
  background: #f8fafc;
}
.muted {
  color: #64748b;
  font-size: 13px;
}
.banner {
  padding: 10px 12px;
  border-radius: 6px;
  margin: 0;
}
.banner-ok {
  background: #ecfdf5;
  color: #047857;
}
.banner-err {
  background: #fef2f2;
  color: #b91c1c;
}
</style>
