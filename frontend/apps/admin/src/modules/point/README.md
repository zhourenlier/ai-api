# 会员积分管理模块 (`frontend/apps/admin/src/modules/point`)

## 职责

承载当前产品子库下的会员积分运营管理（拆分为 `PointsPage.vue`、`PointUserDetailCard.vue`、`PointOpsPanel.vue` 及 `usePointsPage.ts` / `usePointAdjustDialogs.ts` / `usePointOpsTab.ts`）：

- 查看指定用户的实时可用积分汇总（永久/临时/活动/冻结中/在途待扣，支持最多 2 位小数）及分页积分批次明细；
- 管理员手动向用户发放永久/普通临时/活动积分，以及手动核减/冲正用户可用积分（可选 `allowPartial` 允许余额不足时扣至 0）；
- 按年独立物理分表（`user_point_logs_<YYYY>`）与多维条件分页检索积分变动流水；
- 分页检索 `user_point_ops` 积分操作凭证（含状态/类型/幂等键过滤）并支持对滞留处理中单据一键重推队列；
- 配置当前产品的活动积分持有上限（支持 2 位小数）与每次增分刷新有效天数。

## 依赖边界

仅允许通过 `@project/api-client` 调用管理端接口，严禁手写 `fetch`/`axios` 或跨应用导入。
