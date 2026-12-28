# 订单、优惠券、会员套餐授权与支付退款需求与架构规格

- **需求域编号**：`ORDER-COUPON-MEMBERSHIP-001`
- **数据归属**：产品独立子库（`server/data/product` + `server/migrations/product`，Schema 版本 `20261225000003`）
- **当前状态**：已确认并分期实施
- **覆盖范围**：单套餐交易订单（临时表 `temp_orders` + 正式表 `orders` + 零孤儿归因表 `order_extras` + 退款表 `order_refunds` + 异步回调通知表 `order_callbacks`）、优惠券中心（`coupons` + `user_coupons` + `coupon_usages`）、用户会员双态与版本授权账本（`user_memberships` + `membership_grants`）、套餐允许改价与 1~4 数字版本扩展、全局支付/退款统一回调配置（`settings.payment_callback`）、优惠券/0元免付直通、统一支付与退款队列入口及 3 天未付订单自动清理。

---

## 1. 已确认业务决策与防呆约定

1. **一单一套餐 + 允许改价收单**：
   - 每笔订单严格对应唯一一个套餐（`plan_id`），使套餐在 `plans.payment_config` 中配置的专属支付商户（微信/支付宝/Apple IAP）1:1 完美落地。
   - `plans` 新增 `allow_custom_price`（`boolean`，默认 `false`）：**仅当 `allow_custom_price = true` 且由 `Authorization: sysKey <JWT>` 受信任内部/业务子系统调用创建订单时**，允许传入自定义订单金额 `customPriceCents >= 0`、外部单号 `bizOrderNo` 与单笔覆盖 `notifyUrl`；普通 C 端 Bearer Token 调用严禁改价或自定义 `notifyUrl`（防改价与 SSRF 攻击）。
2. **订单双表流转、动态扩展 `params` 与 `order_extras` 零孤儿架构**：
   - 创建订单时仅写入 `temp_orders` 单表（固定 `expire_at = created_at + 3 days`，暂存轻量 `source_id` 与设备/IP/UA）；
   - **支付成功转正**：在同一产品库短事务中，将核心交易列写入 `orders`、将归因环境（`source_id`、设备/IP/UA）与三方支付回调原始报文 `pay_notify_raw` 拆入 `order_extras`（与 `orders` 严格 1:1 绑定），随后物理删除 `temp_orders`；
   - **3 天未支付自动清理**：Worker `Housekeeping` 每日扫描 `expire_at <= NOW()` 的 `temp_orders`，将绑定优惠券置为 `status=3（已失效，不回退）` 并单表物理删除 `temp_orders`，`order_extras` 100% 零孤儿数据。
   - **`orders.params` 通用动态扩展字段**：用于存放不想单独加列扩展的订单附加结构化数据（包含业务子系统收到回调后回传的数据集，支持 JSONB 增量合并写回，强制总体积 `<= 16KB`）。
3. **优惠券规则与原路退回边界**：
   - 支持适用范围：`0=全部套餐`、`1=指定套餐类型`、`2=指定套餐 ID`；支持 `1=固定减免金额（分）`、`2=百分比折扣（1~100 整数，减免百分比，100=全免）`；支持领取窗口、领后有效天数或固定截止日期、总数量与每人限领、`is_public` 公开/隐藏开关、后台指定用户派发与单张紧急作废；后台实时展示**领取人数**与**已使用人数**。
   - **优惠券跟随未支付订单**：下单绑券后进入 `1=待付单占用中`；若 3 天未支付被自动清理，优惠券同步置为 `3=已失效` **绝不回退**。
   - **仅已支付正式单后台退款时原路退回**：保持原 `expire_at` 不变恢复为 `0=未使用`，更新 `coupon_usages` 为 `2=已原路退回` 并同步修正已用张数与已用人数。
4. **用户会员双态判定与纯数字版本授权**：
   - 会员版本固定为数字枚举：`0=无`、`1=标准`、`2=高级`、`3=超级`、`4=旗舰`（数字越大优先级越高）。
   - **会员等级（`level`）仅作保留字段**，套餐与管理员授权只管“会员版本”，不覆盖 `level`（留待后续按消费规则自动升级）。
   - **`user_memberships.status` 双态公式**：`status = 1` 为**永久会员**；`status = 0`（默认）时与 `expire_at > NOW()` 一起判断定期有效会员（预留 `2=禁用`）。
   - **多版本叠加与惰性降级切换**：高版本优先生效，低版本剩余时长自动顺延；读取时若检测到 `status == 0 && expire_at > NOW() && version_expire_at <= NOW()`，自动触发单用户重算切回剩余低版本并刷新 Redis 缓存；退款或管理员撤销某笔 `membership_grants`（来源 `1=订单 / 2=管理员`）时，基于剩余有效授权账本无损重算（永久退款可无损回退至原本剩余的定期有效期）。
   - `GET /api/v1/users/me` 直接附带轻量会员摘要 `{ isMember, status, version, expireAt, level }`。
5. **统一支付/退款入口、0 元/优惠券免付及子系统回调通知**：
   - 凡应付金额 `payable_cents == 0`（优惠券减免 ≥ 订单金额，或套餐/改价本身为 `0 元`），统一走极速免付确认入口 `ConfirmOrderPaid` 迁入正式单并投递 `product.order.paid`；后台退款（强制校验 `fulfill_status == 2` 防异步乱序）统一走 `ConfirmOrderRefunded` 写 `order_refunds` 并投递 `product.order.refunded`。
   - 产品库 `settings` 新增 `key = 'payment_callback'` 配置全局统一支付/退款回调 URL 与 HMAC-SHA256 签名密钥；下单未传 `notify_url` 时自动使用全局地址；Worker 经延迟队列推送 HTTP POST（超时 `<= 5s`，严格校验 `HTTP 200` + `{"code":0}` 或 `"SUCCESS"` 判定成功，失败累计 `fail_count` 并按阶梯延迟重试；响应含 `data` 对象自动合并写回 `orders.params`）。

---

## 2. 数据表清单（产品独立子库 `server/data/product`）

- 既有表扩展：`settings`（新增 `payment_callback` 键）、`plans`（新增 `allow_custom_price` 列及 `plan_info.version` `1~4`）。
- 新增 10 张表（分属 `coupon` / `membership` / `order` 三个数据子包）：
  1. `coupons`（优惠券模板与领取/已用人数统计）
  2. `user_coupons`（我的优惠券实例）
  3. `coupon_usages`（优惠券核销与退款原路退回记录）
  4. `user_memberships`（用户会员实时状态表）
  5. `membership_grants`（会员套餐版本授权记录账本）
  6. `temp_orders`（未支付临时订单表，3 天自动清理）
  7. `orders`（已支付正式订单主表）
  8. `order_extras`（正式订单 1:1 归因环境 `source_id` 与支付原始报文表）
  9. `order_refunds`（订单退款单表）
  10. `order_callbacks`（订单支付/退款异步 HTTP 回调通知表）
