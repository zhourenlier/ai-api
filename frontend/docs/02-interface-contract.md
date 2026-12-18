# 前端接口与状态契约

`server/third_party/openapi/openapi.yaml` 是 Admin 与 Web 的唯一 API 契约。FE-ARCH-001 不修改现有 API 行为；两个应用分别从该文件生成自己的类型文件，并各自在应用内提供私有同名 `@project/api-client`。

## API Client

- 包装层的输入、输出、分页和实体类型必须从生成的 `operations` 或 `components` 推导，禁止复制请求/响应类型。
- 客户端实例由应用注入 `baseUrl`、令牌读取器、未认证回调和请求 ID 生成器；禁止使用全局可变 Token 或跨应用配置。
- 客户端统一设置 `X-Request-ID`、处理响应 envelope，并以类型化错误提供 `httpStatus`、`code` 和 `requestId`。
- 受保护 Admin operation 才携带 Bearer Token；受保护请求 401 触发会话失效，403 只表示权限拒绝，网络/5xx 不得清理会话。
- 必须处理成功、业务错误、非 2xx、非 JSON、网络失败和主动取消。`admin-groups` 与 `permissions` 的列表按契约从 `data.items` 返回。
- Admin 客户端只暴露管理 API；Web 客户端只暴露用户 API。应用源码不得绕过客户端。

## Admin 会话与权限

会话状态为 `unknown`、`authenticated`、`guest`、`recovery-error`。有本地 Token 时，路由守卫先调用 `me` 再决定页面；恢复完成前禁止渲染保护内容。登录成功后返回原目标路由；目标无权限时进入首个允许页面或 403。

| 页面/动作          | 所需权限                                              |
| ------------------ | ----------------------------------------------------- |
| Dashboard          | 已认证                                                |
| 管理员列表         | `system.admin.read`                                   |
| 新增管理员         | `system.admin.create`、`system.admin-group.read`      |
| 编辑管理员         | `system.admin.update`、`system.admin-group.read`      |
| 重置管理员密码     | `system.admin.update`                                 |
| 删除管理员         | `system.admin.delete`                                 |
| 管理员组列表       | `system.admin-group.read`                             |
| 新增管理员组       | `system.admin-group.create`、`system.permission.read` |
| 编辑管理员组       | `system.admin-group.update`、`system.permission.read` |
| 删除管理员组       | `system.admin-group.delete`                           |
| 操作日志、登录日志 | `system.audit-log.read`                               |

缺少辅助读取权限时不请求管理员组或权限目录，并隐藏依赖该目录的动作。菜单、路由和动作权限从同一注册信息计算，禁止维护三套不一致规则。

## Web 路由、多产品缓存与终端

- **仅限 dev/test 环境门禁**：Web 默认仅在 Vite `dev`、`MODE in ['dev','development','local','test']` 或 `VITE_ENABLE_DEV_WEB=true` 时允许访问；生产构建在 `AppRoot.vue` 直接展示 403 拦截提示，不挂载业务路由且不发出 API 请求。
- **多产品动态解析与浏览器缓存**：`X-Product-Key` 按 `URL ?product_key（兼容 ?productKey） → localStorage['project_web_product_key'] → 默认 test` 动态解析。任意页面 URL 只要传入一次合法 `product_key` 即写入 `localStorage`，后续访问不同路由无需重复携带参数即可直接使用；私有 `@project/api-client` 通过 `getProductKey()` 实时注入 `X-Product-Key`，客户端登录 Token 按 `project_web_token:<product_key>` 分产品隔离存储，切换子产品时自动解除上一个产品的 `503 SERVICE_MAINTENANCE` 遮罩。
- 业务路由注册项提供稳定的名称、路径、PC 组件和 Mobile 组件。宽度不超过 767px 使用 Mobile；宽度至少 768px 时，移动/平板 UA（含 iPadOS 触控兼容判定）使用 Mobile，其余使用 PC。断点或方向变化只切换展示组件，Router、Pinia、路由参数和领域状态保持。

导入方向固定为 `pc → shared`、`mobile → shared`；禁止 `pc ↔ mobile` 以及 `shared → pc/mobile`。此处 `shared` 仅属于 Web，不得被 Admin 导入。


## ARCH-REF-001 渐进式结构优化

两个私有 @project/api-client 的出口和错误类型保持兼容；包内类型、错误、传输与端点分别维护。generated.ts 仍只由同一 OpenAPI 生成，无内容修改。Admin 返回解包 data，Web 返回 envelope 的既有差异保持原样。
