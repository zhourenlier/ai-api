/**
 * 模块说明：Web 端优惠券、会员双态与单套餐优惠券免付联调沙盒组合式逻辑。
 */
import { onMounted, ref } from 'vue';
import {
  PLAN_TYPE,
  type ClientCoupon,
  type ClientMembershipSummary,
  type ClientOrderPreview,
  type ClientOrderView,
  type ClientPlan,
  type ClientUserCoupon,
} from '@project/api-client';
import { webSdk } from '../../../app/api';

/** 格式化分金额为两位小数人民币字符串。 */
export function formatYuan(cents: number): string {
  return `¥${(cents / 100).toFixed(2)}`;
}

/** 创建 Web 端领券、会员与免付下单联调状态与方法集合。 */
export function useCommerceSandbox() {
  const loading = ref(false);
  const notice = ref('');
  const errorText = ref('');

  const plans = ref<ClientPlan[]>([]);
  const publicCoupons = ref<ClientCoupon[]>([]);
  const myCoupons = ref<ClientUserCoupon[]>([]);
  const membership = ref<ClientMembershipSummary | null>(null);
  const myOrders = ref<ClientOrderView[]>([]);

  const redeemCode = ref('');
  const selectedPlanId = ref<number>(0);
  const selectedUserCouponId = ref<number>(0);
  const previewResult = ref<ClientOrderPreview | null>(null);
  const activeTempOrder = ref<ClientOrderView | null>(null);

  /** 拉取公开套餐与公开优惠券；已登录时同步加载我的优惠券、会员状态与正式订单。 */
  async function refreshAll() {
    loading.value = true;
    errorText.value = '';
    try {
      const [planList, couponList] = await Promise.all([
        webSdk.plan.list(PLAN_TYPE.MEMBERSHIP),
        webSdk.coupon.listPublic(),
      ]);
      plans.value = planList;
      publicCoupons.value = couponList;
      if (selectedPlanId.value === 0 && planList.length > 0) {
        selectedPlanId.value = planList[0].id;
      }
      if (webSdk.session.isLoggedIn()) {
        const [mineCoupons, mineMember, mineOrders] = await Promise.all([
          webSdk.coupon.listMine({ page: 1, pageSize: 20 }),
          webSdk.membership.getMine(),
          webSdk.order.listMine({ page: 1, pageSize: 20 }),
        ]);
        myCoupons.value = mineCoupons.items;
        membership.value = mineMember;
        myOrders.value = mineOrders.items;
      }
    } catch (err) {
      errorText.value = err instanceof Error ? err.message : String(err);
    } finally {
      loading.value = false;
    }
  }

  /** 领取一张公开优惠券并刷新持券列表。 */
  async function handleClaim(couponId: number) {
    errorText.value = '';
    try {
      const claimed = await webSdk.coupon.claim(couponId);
      notice.value = `领取成功：${claimed.couponName}（持券 ID #${claimed.id}）`;
      await refreshAll();
    } catch (err) {
      errorText.value = err instanceof Error ? err.message : String(err);
    }
  }

  /** 凭兑换码兑换优惠券（支持隐藏全免券）。 */
  async function handleRedeem() {
    if (!redeemCode.value.trim()) return;
    errorText.value = '';
    try {
      const claimed = await webSdk.coupon.redeem(redeemCode.value.trim());
      notice.value = `兑换成功：${claimed.couponName}（持券 ID #${claimed.id}）`;
      redeemCode.value = '';
      await refreshAll();
    } catch (err) {
      errorText.value = err instanceof Error ? err.message : String(err);
    }
  }

  /** 对选中的单套餐与可选优惠券执行下单前算价试算。 */
  async function handlePreview() {
    if (selectedPlanId.value <= 0) return;
    errorText.value = '';
    try {
      previewResult.value = await webSdk.order.preview({
        planId: selectedPlanId.value,
        userCouponId: selectedUserCouponId.value || undefined,
      });
      notice.value = `试算完成：应付 ${formatYuan(previewResult.value.payableCents)}`;
    } catch (err) {
      errorText.value = err instanceof Error ? err.message : String(err);
    }
  }

  /** 创建未支付临时单（自动占用所选优惠券）。 */
  async function handleCreateOrder() {
    if (selectedPlanId.value <= 0) return;
    errorText.value = '';
    try {
      activeTempOrder.value = await webSdk.order.create({
        planId: selectedPlanId.value,
        userCouponId: selectedUserCouponId.value || undefined,
        clientRequestId: `web_${Date.now()}`,
      });
      notice.value = `临时单已创建：${activeTempOrder.value.orderNo}（应付 ${formatYuan(activeTempOrder.value.payableCents)}）`;
      await refreshAll();
    } catch (err) {
      errorText.value = err instanceof Error ? err.message : String(err);
    }
  }

  /** 对当前应付为 0 的临时单发起优惠券/0元免付确认，并刷新会员与订单列表。 */
  async function handlePayByCoupon() {
    if (!activeTempOrder.value) return;
    errorText.value = '';
    try {
      const paid = await webSdk.order.payByCoupon(activeTempOrder.value.orderNo);
      activeTempOrder.value = paid;
      notice.value = `免付确认成功：订单 ${paid.orderNo} 已转入正式表并入队异步履约`;
      await refreshAll();
    } catch (err) {
      errorText.value = err instanceof Error ? err.message : String(err);
    }
  }

  onMounted(() => {
    void refreshAll();
  });

  return {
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
  };
}
