# 前端套餐业务域说明（`plan`）

## 职责范围

本目录记录产品子系统套餐中心（`PRODUCT-PLAN-001`）在 Admin 管理后台与 Web 联调沙盒的前端模块划分与调用约定，完整业务规格详见 [docs/features/product-plans.md](file:///e:/wwwroot/zhourenlier/new/docs/features/product-plans.md)。

## Admin 管理后台（`frontend/apps/admin`）

- **侧栏分组与菜单**：在 `'套餐'` 分组下建立独立菜单：
  - **会员套餐**（`/plans/membership`，权限 `product.plan.membership.read`）
  - **积分套餐**（`/plans/points`，权限 `product.plan.points.read`）
- **模块化目录**（`src/modules/plan/`）：
  - `MembershipPlansPage.vue` + `useMembershipPlansPage.ts`：会员套餐列表、搜索、元/分无损表单编辑与软删除；
  - `PointsPlansPage.vue` + `usePointsPlansPage.ts`：积分套餐列表、搜索、元/分无损表单编辑与软删除；
  - `PlanBaseFields.vue` / `PlanPaymentFields.vue` / `PlanParamsEditor.vue`：高内聚公共表单子组件；
  - `plan-form.ts`：元/分换算、默认值构造与 `params` JSON 校验纯函数。
- **私有 SDK**：统一经 `frontend/apps/admin/packages/api-client/src/modules/plan.ts` 调用 `/admin/v1/membership-plans` 与 `/admin/v1/points-plans`。

## Web 联调沙盒（`frontend/apps/web`）

- **私有 SDK**：在 `frontend/apps/web/packages/api-client/src/modules/plan.ts` 封装 `list({ type })` 与 `get(id)`，按当前选中 `product_key` 自动透传 `X-Product-Key`。
- **联调视图**：在沙盒视图中提供按套餐类型拉取列表与查看唯一套餐详情的交互验证能力。

## 隔离红线

- `apps/admin` 与 `apps/web` 严禁互相导入代码、样式或枚举；所有请求必须经各自私有 `@project/api-client` 发起。
