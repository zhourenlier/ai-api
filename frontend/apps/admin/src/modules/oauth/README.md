# modules/oauth

本目录承载管理后台的第三方多平台登录配置界面，覆盖全局主体/应用账号池及产品级应用选用。

## 职责与暴露能力

- `useOAuthAppsPage.ts`：封装开放平台主体与第三方应用账号池的查询、表单状态、增删改与动态配置校验逻辑。
- `OAuthAppsPage.vue`：系统级「第三方账号池」页面，双 Tab 管理全局应用账号池（PC 网站扫码、微信公众号 H5、微信小程序等）与开放平台主体。
- `ProductOAuthSettingsPage.vue`：产品级「第三方登录配置」页面，按当前选中产品可视化勾选启用的各平台与各端应用，支持多小程序并设置默认主应用。

## 依赖边界与禁止事项

- 仅通过 `useAdminApi()` 调用 `@project/api-client`，严禁手写 `fetch` 或跨应用导入；
- 严禁在前端缓存或回显明文 `AppSecret`。
