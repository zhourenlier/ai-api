# Home 共享状态与联调面板

本目录承载 Web 端首页联调沙盒在 PC 与 Mobile 视图间共享的状态与无终端耦合交互面板：

- `health.ts` & `useHealthStatusView.ts`：服务健康检查 Pinia Store 与双端文案计算 Composable；
- `sandbox.ts`：子产品注册/登录、短信验证码、滑块验证与推广事件上报联调状态；
- `HomeSandboxPanel.vue`：PC 与 Mobile 共享的交互面板模板（按 `variant` 沿用各自终端样式类，不含独立终端 CSS）。

禁止事项：禁止直接导入 `pc/` 或 `mobile/` 目录下的终端视图、终端样式或终端资源。
