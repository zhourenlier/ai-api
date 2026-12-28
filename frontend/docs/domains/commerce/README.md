# 订单、优惠券、会员授权与异步回调业务域（Frontend）

双应用（`apps/admin` 与 `apps/web`）严格物理隔离，均通过各自私有 `@project/api-client`（直连 `openapi.yaml` 强类型 `generated.ts`）访问后端接口。

## 模块布局

- **Admin SDK**（`frontend/apps/admin/packages/api-client/src/modules/`）：`coupon.ts`、`membership.ts`、`order.ts`；
- **Admin 页面**（`frontend/apps/admin/src/modules/`）：
  - `coupon/CouponsPage.vue`（`/coupons`）：模板 CRUD、定向派发、持券作废与核销退回记录；
  - `membership/MembershipGrantsPage.vue`（`/membership-grants`）：实时会员双态查询、管理员手动授 1~4 版本与撤销重算；
  - `order/OrdersPage.vue`（`/orders`）：正式订单与归因/`params` 详情、3 天未支付临时单、退款与滞留单重推履约、全局回调配置（密钥脱敏）与回调任务重推监控。
- **Web SDK**（`frontend/apps/web/packages/api-client/src/modules/`）：`coupon.ts`、`membership.ts`、`order.ts`；
- **Web 联调沙盒**（`frontend/apps/web/src/modules/commerce/`，路由 `/commerce`，含 PC + Mobile 双视图）：公开领券、口令兑券、实时会员状态、单套餐试算、创建临时单与 0 元/优惠券免付确认。
