# 管理后台套餐管理模块（`modules/plan`）

## 职责范围

承接产品子库多类型套餐的后台管理页面，按套餐类型拆分独立菜单，并随顶栏产品切换器（`X-Product-Key`）自动隔离数据：

- `usePlanCrudPage.ts`：泛型套餐管理页 Composable，收口分页查询、二级索引（iOS 商品 ID / 微信商户号 / 支付宝商户号）筛选、快捷启停与软删除公共逻辑；
- `PlanCrudPageShell.vue`：会员套餐与积分套餐共享的筛选栏、公共表格列、分页器与编辑弹窗壳组件（通过具名插槽注入差异权益列与表单）；
- `MembershipPlansPage.vue` / `useMembershipPlansPage.ts`：会员套餐菜单页（`/plans/membership`），管理会员等级、授权时长及可选额外赠送积分；
- `PointsPlansPage.vue` / `usePointsPlansPage.ts`：积分套餐菜单页（`/plans/points`），管理基础积分数、额外赠送积分及有效期天数；
- `PlanBaseFields.vue` / `PlanPaymentFields.vue`：高内聚公共表单片段（公共基础信息、元/分无损换算、支付通道扩展配置与 `params` JSON 编辑）；
- `plan-form.ts`：表单模型定义与纯函数工具。

## 依赖边界与禁止事项

- 所有接口请求必须通过 `useAdminApi()` 调用 `@project/api-client`，严禁手写 `fetch`/`axios`；
- 严禁向 `apps/web` 导出或反向导入任何代码。
