# 产品子系统套餐中心（会员套餐 & 积分套餐）需求与架构规格

- **需求域编号**：`PRODUCT-PLAN-001`
- **数据归属**：产品独立子库（`server/data/product` + `server/migrations/product`）
- **当前状态**：已确认并实施
- **覆盖范围**：单表多态套餐模型（`plans`）、支付公共扩展 JSONB 与 PostgreSQL 二级索引、会员套餐/积分套餐强类型信息校验、后台分类型独立菜单软删除 CRUD、客户端按类型列表与唯一详情只读 API 及 Redis 读缓存；后续支付商户池、交易订单快照、会员授权中心与积分账本仅做架构衔接预留，本期不开发。

---

## 1. 已确认业务决策与防呆约定

1. **单表多态设计（`plans`）**：
   - 表名采用 `plans`（规避 Go / TypeScript 保留关键字 `package`），存放在产品独立子库，天然随 `X-Product-Key` 实现多产品物理隔离。
   - 本期严格开放两种套餐类型：`1 = 会员套餐（membership）`、`2 = 积分套餐（points）`，预留 `3+` 供未来组合包/单次权益扩展。
2. **金额统一整数“分”与价格校验**：
   - 售价 `price_cents` 与划线价 `original_price_cents` 均采用 `BIGINT` 整数“分”（默认币种 `currency = 'CNY'`），杜绝浮点精度误差并无缝对齐微信支付 V3 / 支付宝 / Apple IAP。
   - 约束：`price_cents >= 0`；`original_price_cents >= 0`，且当 `original_price_cents > 0` 时必须满足 `original_price_cents >= price_cents`（`0` 表示不展示划线价）。
   - 管理后台表单以“元（最多两位小数）”友好输入展示，并在提交时无损转换为整数“分”。
3. **软删除与部分唯一索引**：
   - 删除操作一律执行软删除（写入 `deleted_at = NOW()`），保留物理行以兼容未来历史订单快照关联查询。
   - 业务编码 `code`（`^[a-zA-Z0-9_-]{2,64}$`）与 `payment_config->>'ios_product_id'` 均采用 PostgreSQL 部分唯一索引（`WHERE deleted_at IS NULL`），软删除后允许重新创建同名编码或重新绑定同一 iOS 商品 ID。
4. **支付公共扩展（`payment_config JSONB`）与二级索引**：
   - 承载 `wechat_mch_id`（微信支付商户号）、`alipay_mch_id`（支付宝支付商户号）、`ios_product_id`（Apple IAP 商品 ID）、预留 `android_product_id` 与 `auto_renew`（连续订阅标识）。
   - PostgreSQL 表达式二级索引：
     - `uq_plans_ios_product_id`：`UNIQUE` 部分二级索引（非空且未软删），防 IAP 回调反查歧义；
     - `idx_plans_wechat_mch_id`：普通部分二级索引（非空且未软删）；
     - `idx_plans_alipay_mch_id`：普通部分二级索引（非空且未软删）。
   - **C 端安全脱敏**：客户端只读接口严禁下发后端收单商户号（`wechat_mch_id`、`alipay_mch_id`）及后台备注（`remark`），仅下发客户端唤起内购必需的 `iosProductId` / `androidProductId` / `autoRenew`。
5. **按类型强类型校验的 `plan_info JSONB`**：
   - **会员套餐（`plan_type = 1`）**：
     - `level`（会员等级，默认 `1`，必须 `>= 1`）；
     - `duration_unit`（`day` / `month` / `year` / `lifetime`）；
     - `duration_value`（`lifetime` 时固定为 `0`，其余必须 `> 0`）；
     - `bonus_points`（额外赠送积分数，`>= 0`，`0` 表示不赠送）。
   - **积分套餐（`plan_type = 2`）**：
     - `points`（基础购买积分数，必须 `> 0`）；
     - `bonus_points`（额外赠送积分数，`>= 0`）；
     - `expire_days`（积分有效天数，`>= 0`，`0` 表示永久有效）。
6. **`params JSONB` 自定义扩展参数**：
   - 仅允许合法 JSON Object（默认 `{}`），序列化体积上限 `16KB`，用于前端活动透传或自定义 UI 配置。
7. **高频读缓存与降级**：
   - C 端列表（`product:{pid}:plans:list:{type}`）与详情（`product:{pid}:plans:detail:{id}`）统一经 `pkg/redisx` 缓存（TTL 5 分钟，不存在防穿透短缓存 30 秒），Redis 异常自动降级回源产品子库。
   - 后台执行新建、修改、软删除后，立即精确失效对应产品与类型的列表缓存及该套餐详情缓存。

---

## 2. 接口、权限与菜单规范

### 2.1 管理端（`services/admin` & `frontend/apps/admin`）

- **侧栏分组**：新增 `'套餐'` 分组，下设独立菜单 **会员套餐（`/plans/membership`）** 与 **积分套餐（`/plans/points`）**。
- **权限目录**：
  - `product.plan.membership.{read,create,update,delete}`
  - `product.plan.points.{read,create,update,delete}`
- **路由清单**（挂载于 `Authenticate -> ResolveProduct -> Audit -> Authorize`）：
  - `GET/POST /admin/v1/membership-plans`，`GET/PATCH/DELETE /admin/v1/membership-plans/:id`
  - `GET/POST /admin/v1/points-plans`，`GET/PATCH/DELETE /admin/v1/points-plans/:id`
  - 跨类型按 `:id` 操作一律按 `WHERE id = $1 AND plan_type = $2 AND deleted_at IS NULL` 拦截并返回 `404 PLAN_NOT_FOUND`。

### 2.2 客户端（`services/api` & `frontend/apps/web`）

- **路由清单**（挂载于 `ResolveProduct -> CheckProductMaintenance -> OptionalUserAuth -> ResolveDevice -> CryptoTransport`，公开可读，免强制登录）：
  - `GET /api/v1/plans?type=1|2`：返回当前产品下启用（`status = 1`）且未软删除的套餐列表，按 `sort_order ASC, id ASC` 排序。
  - `GET /api/v1/plans/:id`：返回当前产品下唯一启用且未软删除的套餐详情；禁用、软删或不存在统一返回 `404 PLAN_NOT_FOUND`。

---

## 3. 后续业务演进衔接契约（预留，本期不开发）

1. **支付商户池（Phase 2）**：`payment_config.wechat_mch_id / alipay_mch_id` 优先指向主库商户池，为空时回退产品默认收款商户。
2. **订单快照（Phase 3）**：下单时校验套餐启用且未软删，并将 `plan_type`、`code`、`name`、`price_cents`、`payment_config`、`plan_info` 完整固化至 `orders.plan_snapshot`，防止后续改价或软删影响历史订单核销。
3. **权益履约（Phase 4）**：支付成功事件按快照幂等累加 `user_memberships` 授权时长（如 `bonus_points > 0` 同事务发积分）或向 `user_point_wallets` / 分区流水表发放积分。
