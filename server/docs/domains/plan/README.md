# 后端套餐业务域说明（`plan`）

## 职责范围

本目录记录产品子系统套餐中心（`PRODUCT-PLAN-001`）的后端分层实现、缓存策略与约束边界，完整业务规格详见 [docs/features/product-plans.md](file:///e:/wwwroot/zhourenlier/new/docs/features/product-plans.md)。

## 核心落点

| 层级 | 文件路径 | 核心职责 |
| :--- | :--- | :--- |
| 零依赖模型真源 | `server/model/plan.go` | 套餐类型（`1=会员, 2=积分`）、状态（`0=禁用, 1=启用`）、`PlanPaymentConfig`、`MembershipPlanInfo`、`PointsPlanInfo` 与强校验函数 |
| 产品子库 Schema & 迁移 | `server/data/product/ent/schema/plan.go`<br/>`server/migrations/product/20261225000002_add_plans.sql`<br/>`server/data/product/plan.go` | `plans` 表模型、软删除部分唯一索引、JSONB 表达式二级索引（`ios_product_id`、`wechat_mch_id`、`alipay_mch_id`）及 DAO 封装 |
| Redis 键构造 | `server/pkg/redisx/keys/plan.go` | 按 `productId` 构造列表/详情缓存 Key |
| Admin 服务 | `server/services/admin/{model,internal/repository,internal/biz,api/v1}/plan.go` | 会员套餐 `/admin/v1/membership-plans` 与积分套餐 `/admin/v1/points-plans` 独立权限软删除 CRUD 及写后精准缓存失效 |
| API 服务 | `server/services/api/{model,internal/repository,internal/biz,api/v1}/plan.go` | 客户端只读 `/api/v1/plans?type=` 与 `/api/v1/plans/:id`，收单商户号脱敏、Redis 防穿透缓存与异常回源降级 |

## 依赖边界与禁止事项

- Repository 严禁向 Biz 返回 `*ent.Plan` 指针，一律转换为纯领域结构体。
- C 端 API 严禁返回 `wechat_mch_id`、`alipay_mch_id` 及后台内部 `remark`。
- 后台所有删除操作必须为软删除（写入 `deleted_at`），禁止物理 `DELETE`。
