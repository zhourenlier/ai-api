# 订单、优惠券、会员授权、会员积分与异步回调业务域（Frontend）

双应用（`apps/admin` 与 `apps/web`）严格物理隔离，均通过各自私有 `@project/api-client`（直连 `openapi.yaml` 强类型 `generated.ts`）访问后端接口。

## 模块布局

- **Admin SDK**（`frontend/apps/admin/packages/api-client/src/modules/`）：`coupon.ts`、`membership.ts`、`order.ts`、`payment-account.ts`、`point.ts`；
- **Admin 页面**（`frontend/apps/admin/src/modules/`）：
  - `payment/PaymentAccountsPage.vue`（`/payment-accounts`）：全局支付账号池 CRUD（支持支付宝公钥/证书双模式与微信支付公钥/平台证书双模式、多端 AppID 与可选 Secret）及产品级支付宝/微信默认渠道配置；
  - `plan/PlanPaymentFields.vue`：套餐级支付宝与微信收单账号下拉选择器；
  - `coupon/CouponsPage.vue`（`/coupons`）：模板 CRUD、定向派发、持券作废与核销退回记录；
  - `membership/MembershipGrantsPage.vue`（`/membership-grants`）：实时会员双态查询、管理员手动授 1~4 版本与撤销重算；
  - `order/OrdersPage.vue`（`/orders`）：正式订单（支持实付商户订单号/收款商户号/仅重复付款筛选、重复付款标签与来源/衍生单互相跳转）、3 天未支付临时单及「同步支付状态」补偿、退款与滞留单重推履约、全局回调配置（密钥脱敏）与回调任务重推监控；
  - `point/PointsPage.vue`（`/points`）：拆分为 `PointUserDetailCard.vue`、`PointOpsPanel.vue` 与 `usePointsPage.ts` / `usePointAdjustDialogs.ts` / `usePointOpsTab.ts`，提供会员积分实时汇总（含冻结中/在途待扣）与分页批次明细、管理员手动发分/手动核减（支持 `allowPartial` 部分核减）、积分操作单监控与滞留单手工重推、按年独立分表流水检索及活动积分上限/有效天数规则配置（套餐管理同步支持 2 位小数积分与独立 `bonusExpireDays` 赠送有效期）。
- **Web SDK**（`frontend/apps/web/packages/api-client/src/modules/`）：`coupon.ts`、`membership.ts`、`order.ts`、`point.ts`；
- **Web 联调沙盒**（`frontend/apps/web/src/modules/commerce/`，路由 `/commerce`，含 PC + Mobile 双视图及独立 `PointsSandboxCard.vue`）：公开领券、口令兑券、实时会员状态与积分汇总/跨年流水查询、单套餐试算、创建临时单、一键跳转公共收银台与 0 元/优惠券免付确认。
