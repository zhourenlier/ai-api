# 前端测试与校验

FE-ARCH-001 后，测试和夹具归所属应用维护：

- Admin：`frontend/apps/admin/tests`
- Web：`frontend/apps/web/tests`

禁止在 `frontend/tests`、前端根目录或另一应用中提供共享测试帮助代码。两个应用分别执行格式检查、零警告 Lint、严格类型检查、API 生成一致性、单元/组件测试和生产构建；最终由 `task validate` 汇总。

## 结构与契约

- 验证两个独立锁文件和两份私有同名 `@project/api-client` 的真实解析路径。
- 阻止 Admin/Web 交叉导入、根共享运行时代码、Web 的 Element Plus 依赖，以及 PC/Mobile 展示层交叉导入。
- 业务 `src` 禁止 `fetch`、`axios` 和其他手写 HTTP；所属 `packages/api-client` 是唯一允许的传输实现位置。
- 两份生成文件均与唯一 OpenAPI 确定性一致；包装层类型只能引用生成类型。
- Admin 客户端覆盖 Bearer、X-Request-ID、envelope、`data.items`、分页/query、401/403/5xx、业务错误、网络、取消和非 JSON。
- Web 客户端覆盖用户健康接口、base URL、X-Request-ID、envelope 及基础失败语义，且不携带 Admin Token。

## Admin

- 登录：成功、401、网络失败、重复提交、原目标跳转和登出。
- 会话：无 Token、有效 Token、失效 Token、`me` 网络/5xx、恢复重试以及保护页面不闪现。
- 权限：菜单、路由、按钮使用同一规则；缺少管理员组/权限目录辅助权限时不发请求；无页面权限进入 403。
- 管理员与管理员组：加载、空态、正常列表、创建/编辑/删除、重置密码、400/403/404/409/500、root 保护及刷新失败。
- 日志：两类列表的筛选、翻页、空态、失败、操作日志详情和 requestId 展示。
- 路由：Dashboard、兼容业务路径、403、404；小于 1024px 显示不支持终端状态。

## Web

- 终端算法：767/768 边界、1440 桌面、375 手机、820 平板、移动 UA 宽屏、iPadOS、宽屏触控 PC。
- 运行切换：窗口缩放和旋转后视图正确切换，URL、路由参数和 Pinia 状态不丢失。
- 路由完整性：每个注册项同时存在 PC 与 Mobile 组件；任一端缺失即失败。
- 首页：PC/Mobile 分别覆盖健康检查的加载、成功、失败、requestId 和重试。
- 资源边界：PC 与 Mobile 不互相导入组件、布局、样式或素材；shared 不反向依赖展示端。

## 浏览器验收

| 应用  | 视口/设备     | 验收重点                                             |
| ----- | ------------- | ---------------------------------------------------- |
| Admin | 1366x768      | 登录、侧栏、顶栏、面包屑、菜单权限、列表、弹窗和日志 |
| Admin | 小于 1024px   | 仅显示 PC-only 状态，不渲染后台布局                  |
| Web   | 1440x900      | PC 布局和首页                                        |
| Web   | 375x812       | Mobile 布局、文本与触控区域                          |
| Web   | 820x1180 平板 | Mobile 判定、旋转和布局                              |

所有视口要求无元素重叠、文本截断、异常横向滚动、控制台错误或页面错误。最终验证必须在变更日志记录实际命令、结果和未执行原因。

## 2026-08-24 Gate 3/4 结果

- 两个应用分别执行 `npm ci` 成功；Admin `npm run check` 通过 6 个测试文件、41 个测试，Web `npm run check` 通过 7 个测试文件、36 个测试，均包含格式、Lint、类型、OpenAPI 重新生成漂移、禁止手写请求、隔离、测试和生产构建。
- `node server/tests/validation/check-docs.mjs`、`check-changelog.mjs` 和 `check-performance.mjs` 通过；本机没有全局 Task CLI，已用 `go run github.com/go-task/task/v3/cmd/task@v3.44.1 validate` 完整执行统一门禁并通过。
- 当前目录没有 `.git` 元数据，无法执行工作树差异、生成文件 `git diff` 或提交级校验。浏览器控制运行时没有可用浏览器，未执行 1366x768、1440x900、375x812、820x1180 的视觉矩阵；该项必须在具备 Chromium 的 CI 或工作站补测，不能由 jsdom 组件测试替代。


## ARCH-REF-001 渐进式结构优化

新增路由清单唯一性、路由与菜单元数据/组件一致性及页面 composable 的成功、无效参数、权限拒绝、网络/服务异常和重试测试。Web 覆盖迟到加载、加载失败后保留现有视图并报告 Vue 错误，以及再次加载恢复。原 API Client/session/路由测试继续运行。独立执行各应用 check，最后执行统一 validate。

2026-09-21 分项结果：Admin 56 项、Web 39 项测试通过，两套 check 和生产构建通过。Admin 应用独立声明 @types/node 开发依赖，禁止依赖前端根 node_modules 补齐类型。
