# Admin 共享界面能力

此目录存放仅由 Admin 模块复用的错误、空态、时间/金额格式化、正整数输入解析、二次确认执行器与轻量展示组件：

- `format.ts`：`formatDateTime`、`centsToYuan`、`formatMoneyCents`；
- `number-input.ts`：`parseOptionalPositiveInt`；
- `useConfirmMutation.ts`：`runWithConfirm`、`runWithPrompt`（静默处理取消动作并兜底错误提示）；
- `ProductContextBanner.vue`：产品作用域页面顶部未选产品统一告警横幅；
- `AdminPagination.vue`：列表页统一底部分页栏组件；
- `RequestErrorAlert.vue`、`PageStatePanel.vue`、`status.ts`：通用接口错误展示、页面状态与整型状态字典。

允许内容：无业务归属的 Admin 表现层工具，以及不发起 HTTP 的通用错误展示与交互组件。

禁止事项：跨应用复用、API Client 实现、Token 状态、模块权限常量和业务数据请求。

维护方式：组件新增前确认至少两个 Admin 模块真实复用；否则保留在所属模块，避免形成万能共享目录。
