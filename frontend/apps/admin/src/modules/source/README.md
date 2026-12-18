# 推广渠道与事件统计模块

## 职责

- `event-types.ts`：定义 10 类推广闭环整数事件枚举（`1~10`）与中文展示名称映射。
- `SourcesPage.vue`：管理当前所选产品子库的推广渠道列表、新增渠道及受保护默认渠道 `default` 展示。
- `SourceAnalyticsPage.vue`：提供每日每渠道每事件 PV/UV 汇总视图与按设备码 `deviceCode` 追踪单条事件明细轨迹视图。

## 依赖边界与禁止事项

- 所有接口请求必须通过私有 `@project/api-client` 发起，禁止手写 `fetch`/`axios`。
- 禁止跨应用导入 `frontend/apps/web` 中的任何源码。
