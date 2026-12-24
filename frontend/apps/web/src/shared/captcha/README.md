# 滑动拼图人机验证组件 (`src/shared/captcha`)

## 职责

- 基于开源组件 `go-captcha-vue`（v2）封装通用滑动拼图验证弹窗 `SlideCaptchaModal.vue`。
- 所有拼图生成与坐标核验请求均经 `@project/api-client` 的 `sdk.captcha` 发起，验证通过后向上层业务派发一次性 `captchaTicket`。

## 依赖边界与禁止事项

- 严禁手写 `fetch`/`axios`，只能通过传入或默认的 `webSdk.captcha` 调用后端接口。
- 仅在前端 UI 层引入 `go-captcha-vue`，严禁向可移植 `packages/api-client` 引入任何 Vue 依赖。
