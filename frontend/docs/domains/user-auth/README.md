# user-auth（前端认证全生态业务域）

本目录维护管理后台（Admin）与用户联调端（Web）在用户认证全生态下的前端页面状态与私有 SDK 约束。

- **完整需求与架构真源**：见 [docs/features/user-auth-sms-captcha-oauth.md](file:///e:/wwwroot/zhourenlier/new/docs/features/user-auth-sms-captcha-oauth.md)。
- **Admin 管理端交付（`frontend/apps/admin`）**：
  - 私有 SDK 子模块：`packages/api-client/src/modules/oauth.ts`；
  - 系统管理 → 第三方账号池（`/oauth-apps`，`OAuthAppsPage.vue` + `useOAuthAppsPage.ts`）：双 Tab 管理全局应用账号池与开放平台主体，按平台 + 终端形态动态展示回调地址、公众号默认授权模式与密钥掩码（编辑留空不改）；
  - 产品管理 → 第三方登录（`/product-oauth-settings`，`ProductOAuthSettingsPage.vue`）：按当前顶栏选中的 `X-Product-Key` 产品勾选启用的各端应用，支持同产品勾选多个微信公众号/多个微信小程序并指定默认主应用。
- **Web 客户端与可移植 SDK 交付（`frontend/apps/web`）**：
  - 私有零框架 SDK：`packages/api-client/src/modules/{auth,captcha,oauth,user}.ts`；
  - 滑块验证组件：`src/shared/captcha/SlideCaptchaModal.vue`（基于 `go-captcha-vue@^2` 完成滑块核验 → 获取 `captchaTicket` → 触发 `/api/v1/sms/send` 闭环）；
  - `webSdk.oauth` 登录成功后自动将双 Token 写入对应 `productKey` 的隔离会话存储。
