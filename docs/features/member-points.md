# 会员积分系统需求与架构规格（支持 2 位小数）

- **需求域编号**：`MEMBER-POINTS-001`
- **数据归属**：产品独立子库（`server/data/product` + `server/migrations/product`，Schema 版本 `20261230000001`）
- **当前状态**：已确认并实施
- **唯一契约**：`server/third_party/openapi/openapi.yaml`

---

## 1. 已确认业务决策与防呆约定

1. **最多 2 位小数定点精确底座（零 `float64` 误差）**：
   - 数据库所有积分数量列统一使用 `BIGINT` 存储放大 100 倍后的整数（命名后缀 `*_centi`，`100 = 1` 积分，`1 = 0.01` 积分），与项目现有金额 `price_cents` 体系 100% 统一。
   - 领域模型层提供零依赖 `model.PointAmount`（底层 `int64`）：JSON 入参同时兼容数字（`100`、`12.55`）与字符串（`"12.55"`），纯十进制字符切分解析，超过 2 位小数明确拒绝返回 `400 INVALID_POINTS_PRECISION`（严禁静默四舍五入）；出参输出最简精确十进制数字（去多余尾零），安全上限受前端 JS `Number.MAX_SAFE_INTEGER` 约束。
   - 存量 `plans.plan_info` JSONB 中的整数（`points`/`bonus_points`）由 `PointAmount` 自动无损识别，零 DDL 兼容 2 位小数配置。
2. **会员积分表（`user_points`）三类批次模型**：
   - **永久积分（`point_type = 1`）**：每个用户物理唯一 1 条记录（部分唯一索引 `uq_user_points_permanent`），所有永久积分增减与回退均操作此单条记录（`expire_at IS NULL`）。
   - **普通临时积分（`point_type = 2`, `biz_type != 4`）**：支持多条独立批次记录（如购买带有效期的积分套餐、会员套餐定期赠分、管理员限时发放），各自维护独立 `balance_centi` 与 `expire_at`。
   - **活动积分（`point_type = 2`, `biz_type = 4`）**：每个用户物理唯一 1 条合并临时池记录（部分唯一索引 `uq_user_points_activity`）；产品级 `settings.points` 配置持有上限 `activity_max_points` 与有效天数 `activity_expire_days`；每次增加活动积分时若旧记录已过期先清零并记过期流水再入账，未过期则累加封顶截断，仅当实际入账 `> 0` 时顺延刷新 `expire_at = max(原未过期 expire_at, NOW() + activity_expire_days)`。
3. **积分记录表（`user_point_logs_<YYYY>`）按年独立物理分表与自动建明年表**：
   - **采用顶层独立物理分表（非 PG 分区父表）**：按业务时区（`analytics.timezone`，默认 `Asia/Shanghai`）直接创建独立物理表 `user_point_logs_2026`、`user_point_logs_2027`…（单列主键 `PRIMARY KEY (id)` + 5 个标准索引）。
   - 建库/迁移（`Provisioner`）及 Worker `log_partitions` 每日定时巡检自动幂等创建**当年 + 明年**年度独立表，写入前更有非事务连接池建表确认双保险（防事务内 `42P01`/`25P02` 中止）；历史年份物理表永久保留绝不自动删除；查询未建年份表优雅返回空列表。
4. **积分扣费与回退队列幂等及 FEFO 扣减顺序**：
   - 引入不分区凭证表 `user_point_ops`，**`idempotency_key` 全表唯一（`UNIQUE(idempotency_key)`）**，跨年、跨操作类型全局防重，并保存精确到 `0.01` 的拆桶快照 `allocations`；若同一 `idempotency_key` 被跨用户复用返回 `403 POINT_OP_FORBIDDEN`，被用于不同操作类型或不同业务参数返回 `409 IDEMPOTENCY_KEY_CONFLICT`。
   - **扣积分（`POST /api/v1/points/deduct`，仅限 `sysKey`）**：API 侧短事务按用户锚点锁校验 `实时可用总余额 - 在途待扣额` 防并发超扣，写入 `status=1` 幂等单并推入独立队列 `{prefix}.points.worker`（绑定 `points.shared.#`，Outbox 兜底），立即返回极简操作数据（`actualPoints` 显式输出含 `0`）；Worker 异步按 **“先临时（`expire_at ASC, id ASC`）→ 后永久”** 逐桶扣减、落 `allocations` 与当年流水表。
   - **回退积分（`POST /api/v1/points/refund`，仅限 `sysKey`）**：仅允许回退业务消费单（`biz_type = 5`，订单退款回收单返回 `409 POINT_OP_NOT_REFUNDABLE`），按原扣费单 `allocations` 精准原路退回对应 `user_points` 记录（支持全额或分次部分回退，部分回退按逆序优先退回永久积分 → 晚到期临时 → 早到期临时）；原临时记录若已过期保持原 `expire_at` 不延期并拆清自然过期与退回即失效流水，活动积分回退亦不刷新有效期。
   - **查操作状态（`GET /api/v1/points/ops`，仅限 `sysKey`）**：凭全表唯一 `idempotencyKey` 即可查询（`opType` 为可选过滤参数）。
5. **套餐与订单退款闭环、反套利追偿及过期清理**：
   - 积分套餐（`plan_type = 2`）：`expire_days == 0` 入永久单行，`> 0` 新建临时批次；幂等凭证 `order_paid:<orderNo>`；
   - 会员套餐赠分（`plan_type = 1`, `bonus_points > 0`）：跟随本次会员套餐周期（`lifetime` 入永久单行，`day/month/year` 按对应周期新建临时批次）；幂等凭证 `order_bonus:<orderNo>`；
   - 订单退款（`product.order.refunded`，幂等凭证 `order_refund:<orderNo>`）：
     - 严格查询该订单实际发分凭证（未实际发分则仅写免扣占位凭证并拦截迟到支付消息，绝不误扣用户自有积分）；
     - 若原订单临时桶已过期，剔除自然过期未消费额度后仅按净消费额回收，避免跨期双重扣减；
     - 优先从该订单实际入账 `BucketID`（永久单优先永久桶）扣回，不足部分按常规顺序补扣，最多扣至 `0`（绝不出负分）；
     - 若因用户先消费扣光导致订单退款出现未足额追偿欠额（`actual_centi < points_centi`），后续消费回退落账时同事务自动优先冲抵欠额，堵死套利漏洞；
   - Worker 每日 `point_expiration` 定时任务使用 `FOR UPDATE SKIP LOCKED` 将已过期且未冻结的临时/活动批次自由余额归零、补写 `到期失效` 年度流水并失效受影响用户 Redis 缓存。
6. **P0~P2 全量运营、交易与容量治理增强（`20261230000001`）**：
   - **管理员手动核减/冲正（`POST /admin/v1/point-deductions`，独立高危权限 `product.points.deduct`）**：避让冻结与在途预占，默认余额不足拦截（`409 INSUFFICIENT_POINTS`），支持 `allowPartial: true` 扣尽净可用余额至 `0`（绝不负分）；写入 `biz_type = 9 (后台核减)` 凭证与流水（禁止子系统当消费单回退）。
   - **后台操作单排查与滞留重推（`GET /admin/v1/point-ops`、`POST /admin/v1/point-ops/:id/requeue`）**：支持按状态/类型/幂等键排查 `Pending`/`Failed`/`Frozen` 单据及拆桶明细，支持滞留 ≥5s 异步单手动重推；用户批次接口支持 `includeInactive`、`page`、`pageSize` 分页。
   - **积分套餐双桶独立有效期（`PointsPlanInfo.bonus_expire_days`）**：`nil` 兼容历史跟随 `expire_days`，独立配置时按“基础 `order_paid` + 赠分 `order_bonus`”拆桶履约（如买永久分送 7 天临时分），退款按本单临时桶优先再永久桶回收。
   - **跨年流水无缝分页（`GET /api/v1/users/me/point-logs`）**：未显式锁定 `year` 时采用 `[当年 Y, 上年 Y-1]` 相邻双年表分段偏移分页，消除 1 月初跨年空屏断层；显式指定年份时严格单表查询并附带 `prevYearAvailable` 提示。
   - **账号注销积分清零与跨桶垫扣永久分置换**：`CancelUserWithLog` 同事务取消冻结、清零有效余额记 `biz_type = 10` 流水并写入注销备份 `points_snapshot`；订单退款若跨桶垫扣了用户自有永久分则记入 `swap_perm_pending_centi`，后续原临时桶消费取消回退时优先置换归还到用户永久桶。
   - **两阶段桶级预冻结/按实结算/解冻（`POST /api/v1/points/{freeze,settle,unfreeze}`）**：`user_points.frozen_centi` 实现桶级精准锁定，冻结不写消费流水，按实结算仅写 1 条干净消费流水（支持 `0` 消耗结算且支持后续原路回退），冻结期已过期临时桶释放时自动失效绝不复活；Worker `point_history` 每日自动释放超 24 小时僵尸冻结单，并分批物理清理超过 **180 天** 的已结清终态操作单与已过期/已耗尽普通临时死批次（永久行与活动行永不删除）。

---

## 2. 数据表与唯一约束（产品子库）

| 表名 | 分区 / 分表策略 | 核心唯一约束与防呆约束 |
| :--- | :--- | :--- |
| `user_points` | **`PARTITION BY HASH (user_id)` 20 分区**（`user_points_p00`~`p19`） | `PRIMARY KEY (id, user_id)`；`uq_user_points_permanent (user_id) WHERE point_type = 1`；`uq_user_points_activity (user_id) WHERE biz_type = 4`；全路径带 `user_id` 触发 `1/20` 单分区裁剪 |
| `user_point_ops` | 不分区单表 | `UNIQUE (op_no)`；**`UNIQUE (idempotency_key)`（全表唯一）**；`CHECK (points_centi > 0)` |
| `user_point_logs_<YYYY>` | **按年顶层独立物理分表**（无分区父表） | 单列主键 `PRIMARY KEY (id)`；按 `analytics.timezone` 自动预建当年与明年独立表，历史年份永久保留 |
| `user_coupons` | **`PARTITION BY HASH (user_id)` 20 分区**（`user_coupons_p00`~`p19`） | `PRIMARY KEY (id, user_id)`；存量数据无损迁移，领券/查券/锁券/核销/退券全部裁剪至 `1/20` 分区 |
| `processed_messages`（主库+产品库） | 不分区 + **30 天定时分批清理** | 保留 `UNIQUE (consumer, message_id)` + `processed_at` 索引，由 `housekeeping.tasks.processed_messages` 每日分批清理超 30 天记录 |

---

## 3. 接口与权限矩阵

| 端 | 方法与路径 | 鉴权 / 权限码 | 说明 |
| :--- | :--- | :--- | :--- |
| API | `GET /api/v1/users/me/points` | `RequireUserAuth` | 查询实时可用/永久/临时/活动/在途待扣与最近到期汇总（15s Redis 缓存） |
| API | `GET /api/v1/users/me/point-logs` | `RequireUserAuth` | 按 `year`（对齐 `analytics.timezone`）分页查个人流水 |
| API | `POST /api/v1/points/deduct` | `RequireUserAuth + RequireInternalSysKey` | 幂等受理扣分并推入 `points` 队列 |
| API | `POST /api/v1/points/refund` | `RequireUserAuth + RequireInternalSysKey` | 幂等受理消费原路回退并推入 `points` 队列 |
| API | `POST /api/v1/points/grant` | `RequireUserAuth + RequireInternalSysKey` | 幂等受理活动/临时/永久发放并推入 `points` 队列 |
| API | `POST /api/v1/points/freeze` | `RequireUserAuth + RequireInternalSysKey` | 两阶段桶级预冻结积分（不写消费流水） |
| API | `POST /api/v1/points/settle` | `RequireUserAuth + RequireInternalSysKey` | 按实际消耗确认结算预冻结单并释放未用差额 |
| API | `POST /api/v1/points/unfreeze` | `RequireUserAuth + RequireInternalSysKey` | 全额取消解冻预冻结单（零消费流水） |
| API | `GET /api/v1/points/ops` | `RequireUserAuth + RequireInternalSysKey` | 按全表唯一 `idempotencyKey`（可选 `opType` 1~6）查操作状态 |
| Admin | `GET/PATCH /admin/v1/product-settings/points` | `product.setting.read` / `product.setting.update` | 读/写活动积分上限与有效天数（5m Redis 缓存，更新主动失效） |
| Admin | `GET /admin/v1/product-users/:id/points` | `product.points.read` | 查询指定用户实时汇总（含冻结）与分页批次明细 |
| Admin | `POST /admin/v1/point-grants` | `product.points.grant` | 管理员手动发分（写审计日志与当年流水） |
| Admin | `POST /admin/v1/point-deductions` | `product.points.deduct` | 管理员手动核减/冲正积分（支持可选 `allowPartial` 扣尽可用） |
| Admin | `GET /admin/v1/point-ops` | `product.points.read` | 多维分页检索 `user_point_ops` 操作凭证与失败/冻结状态 |
| Admin | `POST /admin/v1/point-ops/:id/requeue` | `product.points.grant` | 手动重推滞留处理中的异步队列积分操作单 |
| Admin | `GET /admin/v1/point-logs` | `product.points.read` | 按 `year`/`userId`/`bizType`/`direction`/`idempotencyKey` 分页查全量流水 |
