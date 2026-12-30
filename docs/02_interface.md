# 全局接口基线

ADMIN-001 与 FE-ARCH-001 的唯一 API 契约为 `server/third_party/openapi/openapi.yaml`。所有 JSON 响应使用 `code`、`message`、`data`、`requestId`；后台接口使用 Bearer JWT 和操作级 `x-permission`。本次前端架构改造不改变路径、方法、Schema、错误码、鉴权或权限声明。

## 应用私有客户端

- Admin 与 Web 各自在应用内部维护一个名称均为 `@project/api-client` 的私有包，并通过应用内 `file:packages/api-client` 依赖解析；禁止解析前端根目录或另一应用的同名包。
- 两份 `generated.ts` 均直接由唯一 OpenAPI 生成并独立校验。包装层的请求、响应、分页和实体类型必须从生成的 `operations` 或 `components` 推导，禁止复制契约 DTO。
- Admin 客户端只导出管理 API；Web 客户端只导出用户 API。两者可独立实现相同的传输约束，但不得通过共享源码消除重复。
- 客户端使用实例工厂接收 `baseUrl`、令牌读取器、未认证回调和请求 ID 生成器，不使用跨应用或进程级可变全局配置。
- 每次请求设置 `X-Request-ID` 并解析响应 envelope。统一错误至少保留 HTTP 状态、业务 `code` 和服务端 `requestId`，并区分 401、403、5xx、网络失败、主动取消和非 JSON 响应。
- Admin 只在受保护 operation 上附加 Bearer Token；只有受保护 operation 的 401 才清理会话。`/admin/v1/admin-groups` 与 `/admin/v1/permissions` 按契约从 `data.items` 解包。

## Admin 状态与权限

会话状态固定为 `unknown`、`authenticated`、`guest` 和 `recovery-error`（名称可等价但语义不可合并）。无 Token 时直接进入 `guest`；有 Token 时在路由放行前通过 `/admin/v1/auth/me` 恢复身份。401 清理 Token 并进入登录页；网络或 5xx 保留 Token，显示可重试恢复状态，禁止短暂渲染受保护页面。

| 功能               | 进入/读取权限             | 额外操作权限                                                                                                                                                                   |
| ------------------ | ------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| Dashboard          | 已认证                    | 无新增权限码                                                                                                                                                                   |
| 管理员列表         | `system.admin.read`       | 新增：`system.admin.create` + `system.admin-group.read`；编辑：`system.admin.update` + `system.admin-group.read`；重置密码：`system.admin.update`；删除：`system.admin.delete` |
| 管理员组           | `system.admin-group.read` | 新增：`system.admin-group.create` + `system.permission.read`；编辑：`system.admin-group.update` + `system.permission.read`；删除：`system.admin-group.delete`                  |
| 操作日志、登录日志 | `system.audit-log.read`   | 只读                                                                                                                                                                           |

菜单、路由和页面动作使用同一权限注册信息。缺少辅助读取权限时不请求对应目录并隐藏相关新增/编辑动作；权限不足进入 403。root 管理员与 root 组的危险操作始终禁用并显示受保护原因，服务端授权和 root 保护仍为最终判断。

## Web 终端契约

- 每条业务路由在同一注册项中同时声明 `pc` 与 `mobile` 组件；缺少任一端视图即结构校验失败。
- 视口宽度不超过 767px 时使用 Mobile；宽度至少 768px 时，移动/平板 UA（包含 iPadOS 的触控兼容判定）继续使用 Mobile，其余使用 PC。单纯存在粗指针或触摸能力不能把宽屏触控 PC 判为 Mobile。
- 监听断点和屏幕方向变化，仅替换展示组件，不重建 Router、Pinia 或领域状态。
- PC 与 Mobile 可导入 Web 内部 `shared` 的路由、状态、领域 composable 和 API Client，但不得互相导入组件、布局、样式或素材；`shared` 不得反向依赖任一展示端。


## ARCH-REF-001 渐进式结构优化

唯一 OpenAPI 内容保持不变；URL、HTTP 方法、envelope、权限码、Ent schema 和消息 JSON 均无变化。新增 WithTransactionProviders 是 Data 内部使用接口，回调仅获得事务绑定集合。Worker 新消费包通过 IsProcessed/MarkProcessed 窄接口访问持久化；两个前端客户端的导出名称、类型、错误实例和返回方式兼容。

## MULTI-PRODUCT-001 多产品分库、维护通知与状态码契约

- OpenAPI 升级至 `0.3.0`，新增产品管理（`/admin/v1/products*`）、单产品维护通知（`/admin/v1/maintenance-notices*`）、管理端产品用户（`/admin/v1/product-users*`）及用户端注册/查询（`/api/v1/users*`）共 15 个接口。
- 产品域与用户端业务接口强制在 Header 中传入 `X-Product-Key`（格式 `^[a-z][a-z0-9_]{1,31}$`）；Admin 新增 `system.product.*`、`system.maintenance.*`、`product.user.*` 权限码。
- HTTP 状态码统一收敛为 `200/201/202/400/401/403/404/409/429/500/503`，业务响应码与消息队列错误码完整定义见 `server/docs/02-api-contract.md`。
- Admin 前端私有 `@project/api-client` 支持 `productScoped` 自动注入当前选中产品的 `X-Product-Key`；Web 前端私有 `@project/api-client` 强制注入 `VITE_PRODUCT_KEY` 并在捕获 `503 SERVICE_MAINTENANCE` 时统一渲染维护公告页。

## RULES-UPDATE-001 状态码白名单扩展（`429` 限流与配额）

- 在原 10 个标准状态码基础上新增 `429 Too Many Requests`，完整允许集合为 `200/201/202/400/401/403/404/409/429/500/503`（由 `server/tests/validation/check-contract.go` 自动校验）。
- `429` 仅用于接口速率限制（业务码 `RATE_LIMITED`）与周期配额超限（业务码 `QUOTA_EXCEEDED`），触发时响应头携带整型秒数 `Retry-After`，响应体保持统一信封 `{ code, message, data, requestId }`，详见 `server/docs/adr/0006-rate-limiting.md`。
