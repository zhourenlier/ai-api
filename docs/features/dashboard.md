# 经营数据大盘规格（DASHBOARD-001）

## 1. 架构设计与数据链路

为避免打开工作台时实时全表聚合拖垮生产库，大盘采用**“Redis HyperLogLog 轻量记 DAU + Worker 定时预聚合落双库日汇总表 + 工作台直查汇总表”**的三段式架构：

1. **DAU 轻量采集**：C 端 `api` 在 `OptionalUserAuthMiddleware` 鉴权成功后通过 `redisx.DAUStore` 调用 Redis 5.x 原生 `PFADD dau:{productId}:{YYYY-MM-DD} {userId}`（TTL 72h，异常静默跳过）；聚合时取 `max(Redis PFCOUNT, 当日登录/新增去重人数)` 兜底。
2. **Worker 滚动聚合（`stat_rollup`）**：
   - 每 **10 分钟** 遍历全部已就绪产品刷新当日 `stat_daily_overview`、`stat_daily_plan` 并同步 Upsert 至主库 `stat_platform_daily`；
   - 每日 **01:00** 固化前日最终数据；支持 `-run-once=rollup:stats` 手动补跑今日与昨日；
   - 全部写入使用 `INSERT ... ON CONFLICT DO UPDATE` 幂等落盘，金额字段恒为整数分（`BIGINT`）。
3. **双视角查询与严格权限隔离**：
   - 平台全局大盘（`GET /admin/v1/dashboard/platform`，权限 `system.dashboard.read`）：直查主库 `stat_platform_daily`，强制叠加 `Principal.AllowedProductIDSlice()` 过滤；
   - 单产品经营大盘（`GET /admin/v1/dashboard/product`，权限 `product.dashboard.read`，受 `CheckProductScope` 保护）：查询当前产品子库日汇总、套餐营收 Top 10 与渠道转化 Top 10（关联 `sources`、`source_daily_stats`、`order_extras`、`orders`）。

---

## 2. 数据库迁移

- 产品子库：[20261231000001_add_dashboard_stats.sql](file:///e:/wwwroot/zhourenlier/new/server/migrations/product/20261231000001_add_dashboard_stats.sql)（`stat_daily_overview`、`stat_daily_plan`，`ProductSchemaVersion` 升级至 `20261231000001`）。
- 主库：[20261231000002_add_stat_platform_daily.sql](file:///e:/wwwroot/zhourenlier/new/server/migrations/master/20261231000002_add_stat_platform_daily.sql)（`stat_platform_daily`）。

---

## 3. 前端可视化

- 管理端工作台（`DashboardPage.vue`）按需引入 `echarts`（`LineChart`/`BarChart`/`FunnelChart`），提供平台全局 / 当前产品双视角切换、快捷日期与自定义区间筛选、6 项 KPI 卡片、双趋势图、产品排行表、转化漏斗及套餐/渠道 Top 10；产品视角自动 `watch(currentProductKey)` 刷新，`DashboardChart.vue` 在 `onUnmounted` 严格释放 ECharts 实例与事件监听。
