# Admin 私有包

本目录只存放 Admin 应用私有的可发布源码包。目前仅包含本应用的 `@project/api-client`。

允许内容：由唯一 OpenAPI 生成的类型、Admin API 的传输封装及其包级配置。

禁止事项：引用 Web、前端根共享源码、页面状态、Pinia、Vue 组件、真实 Token 或环境密钥。

维护方式：OpenAPI 变化后从 Admin 根目录运行 `npm run api:generate`，并通过应用内 API 校验后再提交生成文件。
