# 核心业务更新日志

本文件是项目唯一的核心业务更新日志。新增条目必须按日期倒序放在最前方，并使用规定标题和完整字段。

## [2026-09-21] 全栈架构 — 事务、消息管线与前端模块职责整理

- 需求/业务域编号：ARCH-REF-001、ADMIN-001、FE-ARCH-001。
- 变更范围：事务作用域 Provider 集合、Repository 转换/错误映射、消息客户端与 Worker 消费/处理/确认策略拆分；Admin 路由清单、启动模块和页面 composable；双私有 API Client 内部分责及 Web 视图加载；新增集中测试和边界门禁。
- API/数据/权限/消息影响：OpenAPI、Ent schema、权限码、消息 JSON 和 ACK/重试/DLQ 语义均不变；无迁移、新增运行时依赖或跨应用共享包；Admin 新增 @types/node 开发依赖和锁定记录，用于应用自身的隔离脚本测试类型检查。
- 验证：分项验证已通过 Go 单元/契约测试（含事务绑定、Repository 映射、Worker 20 个时序场景）、vet、格式、架构/业务注释/契约/密钥/文档/日志/性能门禁；Admin 8 文件 56 项测试、Web 7 文件 39 项测试及两套独立 check/生产构建通过。最终 `go run github.com/go-task/task/v3/cmd/task@v3.44.1 validate` 已完整执行通过（退出码 0）。`go test -tags=integration ./tests/integration/... -v` 编译通过，3 项测试因未设置 RUN_INTEGRATION=1 安全跳过，未实测外部 MySQL/RabbitMQ。未执行浏览器视觉矩阵。当前目录无 .git，不能执行提交级差异校验或创建分阶段提交；Task CLI 未全局安装，使用固定版本 go run 运行相同 Taskfile。
- 流程日志与性能影响：保留现有日志字段、错误码及指标语义，未增加 SQL、HTTP 或消息请求；生产构建入口 Admin JS 515.08 kB（gzip 178.38 kB）、Web JS 98.42 kB（gzip 38.64 kB）；PC/Mobile 视图仍为独立异步 chunk。Admin 既有 >500 kB 提醒继续存在；未声称外部 P50/P95 改善。
- 风险和回滚：主要风险为事务作用域逃逸、确认顺序改变、路由权限漂移与拆分后导入错误，均由行为测试和门禁覆盖。恢复此变更前的应用源码与对应构建即可回滚，不需要数据库或消息迁移。外部 MySQL/RabbitMQ 与浏览器视觉矩阵未验证时须明确记录。

## [2026-08-24] 前端架构 — Admin 与 Web 双应用完全隔离

- 需求/业务域编号：FE-ARCH-001、ADMIN-001
- 变更范围：先行固化前端双应用架构和验收基线；Admin 定义为使用 Element Plus 的 PC-only 后台，覆盖登录、会话、权限菜单和既有 ADMIN-001 页面；Web 定义为单应用 PC/Mobile 成对视图架构，本期只交付首页壳层和异常状态。两个应用分别维护依赖、锁文件、配置、源码、测试、素材、样式、构建产物和私有同名 `@project/api-client`，禁止共享运行时资源；前端测试从根级集中目录迁入各应用。
- API/数据/权限/消息影响：OpenAPI 路径、方法、Schema、错误码、Bearer 鉴权、权限码、MySQL、RabbitMQ 和服务端行为均不变；Admin/Web 将分别从唯一 OpenAPI 生成私有客户端。前端权限矩阵新增菜单、路由、页面动作和辅助目录请求的统一约束，但不新增服务端权限码；管理员组和权限目录按既有契约解包 `data.items`。
- 验证：两个应用分别执行 `npm ci` 成功；Admin `npm run check` 通过格式、Lint、类型、OpenAPI 重新生成漂移、禁止手写请求、隔离、6 个测试文件/41 个测试和生产构建，Web 对等门禁通过 7 个测试文件/36 个测试。`node server/tests/validation/check-docs.mjs`、`check-changelog.mjs`、`check-performance.mjs` 通过。本机没有全局 Task CLI，已用 `go run github.com/go-task/task/v3/cmd/task@v3.44.1 validate` 完整执行发布门禁并通过。当前目录无 `.git` 元数据，无法执行工作树差异、生成文件 `git diff` 或提交级校验；浏览器控制运行时没有可用浏览器，未执行 1366x768、1440x900、375x812、820x1180 视觉矩阵，须在具备 Chromium 的 CI 或工作站补测。
- 流程日志与性能影响：两份私有客户端均设置 `X-Request-ID`，失败状态保留服务端 `requestId`，不改变后端审计、数据库或消息日志。Admin 初次入口 JS 为 514.66 kB（gzip 178.16 kB），最终修复后为 514.87 kB（gzip 178.29 kB），仍有 Vite 大于 500 kB 告警；Web 初次入口 JS 为 98.32 kB（gzip 38.58 kB），最终为 98.37 kB（gzip 38.61 kB），且 PC/Mobile 页面保持独立异步 chunk。完全隔离导致两份客户端的重复空间为已接受成本；浏览器首屏、交互、P50/P95 和真实接口等待尚未测量。
- 风险和回滚：主要风险是同名私有包错误解析、遗留根 `node_modules` 掩盖依赖、权限规则不一致、触屏 PC 误判 Mobile、PC/Mobile 视图漂移及 Task/CI 未同步。前端根 package、锁文件和运行时源码已删除，但本机仍有 `.gitignore` 下的 `frontend/node_modules` 遗留目录；两次清理尝试均被环境策略在进程创建前阻断，该目录不属于交付文件，CI 从两个应用各自执行 `npm ci`，后续应在允许安全递归删除的环境中清理。回滚时恢复原前端根 workspace、共享客户端、集中测试配置和两个应用旧入口；无后端、数据库、权限或消息回滚。回滚后不得保留只完成一半的新目录或让两种依赖模式并存。

## [2026-08-21] 平台基础设施 — 服务端分层解耦与可靠性整改

- 需求/业务域编号：PLATFORM-004、ADMIN-001
- 变更范围：新增无 Gin/Ent 依赖的 admin 领域模型和领域错误；API v1 改用窄 Usecase 接口及显式 DTO，Biz/Repository/Data 恢复单向依赖；管理员组、root 初始化和日志清理改为真实事务；统一管理写操作审计；Worker 增加精确事件注册表、成功后幂等标记、确认式发布/重试、指标和持久化 DLQ；删除未使用缓存、邮件、helper 与旧 JWT Gin Middleware，并增加密钥扫描。
- API/数据/权限/消息影响：URL、HTTP 方法、状态码、响应 envelope、权限码和 MySQL 表结构不变；OpenAPI 补齐 operationId、参数、请求体、分页和 400/401/403/404/409/500 Schema，已重新生成 `@project/api-client`；未修改 Ent Schema、未产生迁移；未知/非法事件由静默消费改为 DLQ，处理成功后才写 `consumer + message_id`，publisher/retry 均等待 deferred confirm。
- 验证：已通过 `go run github.com/go-task/task/v3/cmd/task@v3.44.1 validate` 完整执行统一门禁，包括 `gofmt`/`go vet ./...`/`go test ./...`、Wire、OpenAPI 客户端、前端格式/Lint/类型/测试、Go 导入图、Operate 事务、Gin/OpenAPI、密钥、Ent/MySQL/Provider/文档/日志/性能校验；`go test -tags=integration ./tests/integration/...` 亦通过编译，但未设置 `RUN_INTEGRATION=1`，外部链路安全跳过。当前工作站没有全局 Task CLI；外部 MySQL/RabbitMQ 未提供，真实链路仍须在受控环境执行 `task integration:test`。
- 流程日志与性能影响：审计失败记录请求、操作者、权限、动作、目标、结果和错误码且不改写业务响应；消息失败日志记录 message/event/correlation/retry 上下文并更新注入指标。组列表成员数由加载全部管理员实体改为单次聚合查询，组关联校验改为批量查询；本机未连接外部数据库/消息代理，P50/P95 与吞吐需按性能文档补测。
- 风险和回滚：直接发布仍不具备数据库与消息原子性，确认失败只告警和计数；处理器必须按 `message_id` 保证自身副作用幂等。回滚可恢复上一应用与生成客户端，无数据库回滚；疑似 webhook 凭据已从工作区移除，仍必须由运维在仓库外撤销或轮换并视需要清理历史。

## [2026-07-31] 平台基础设施 — 服务分层、公共 HTTP 能力与业务注释门禁

- 需求/业务域编号：PLATFORM-003
- 变更范围：新增 `services/common` 的 Health 与 HTTP 中间件 Provider；admin 重构为模块化 Repository、Usecase、`api/v1` Server 和路由；api 重构为公共健康检查路由与服务级 engine；管理员受控命令改为 Wire 装配；管理端认证与权限校验拆分为独立 Gin 中间件；业务层函数补齐中文职责与关键约束注释，并加入 AST 门禁。
- API/数据/权限/消息影响：OpenAPI、路径、方法、响应、JWT/RBAC 权限、Ent 模型及 RabbitMQ 语义均不变；前端 API Client 无变更。
- 验证：已重新生成 api、admin、bootstrap、purge-logs Wire 文件，执行 Go 格式化、`go vet ./...`、`go test ./...`、README/CHANGELOG/Ent/MySQL/Provider/Wire/业务注释/流程日志/性能校验；当前工作站未安装 Task，故无法直接执行 `task validate`，前端等价检查单独执行。
- 流程日志与性能影响：请求追踪、访问日志、CORS 与 HTTP 审计挂钩统一到 common；业务审计记录仍由 AuditLog Usecase 写入。未改变 SQL 或外部调用，需在受控环境比对健康、认证和列表时延。
- 风险和回滚：主要风险是路由/中间件装配偏差；回滚时恢复上一应用版本及对应 Wire 生成文件，无需数据迁移或前端回滚。

## [2026-07-31] 平台基础设施 — Provider 分层与集中黑盒测试

- 需求/业务域编号：PLATFORM-002
- 变更范围：配置回归参考项目的 `conf` Provider；MySQL 数据访问拆分为表级 Provider 与多表 Operate Provider；RabbitMQ 统一为单一 Provider；后端和前端测试、夹具及校验集中至顶层 tests 目录。
- API/数据/权限/消息影响：OpenAPI、Ent Schema 和权限语义不变；数据访问不再在 internal Repository 构造查询；RabbitMQ 仍使用事务提交后直连发布、publisher confirm、重试与死信。
- 验证：已重新生成 API/Admin Wire，执行 Go 编译和集中单元测试；前端集中 Vitest 测试、类型检查和 Lint 由 `task validate` 统一执行。外部 MySQL、Redis、RabbitMQ 集成测试仅在 `RUN_INTEGRATION=1` 时执行。
- 流程日志与性能影响：消息发布失败继续要求记录结构化事件上下文和指标；性能基线与流程日志校验脚本迁入 `server/tests/validation`。
- 风险和回滚：实际配置改为显式 `-config`/`CONFIG_FILE`，部署需提供未提交配置；回滚时恢复旧代码和配置样例，不能恢复已删除的真实凭据。

## [2026-07-30] 后台管理 — 管理员、RBAC 与审计日志

- 需求/业务域编号：ADMIN-001
- 变更范围：新增后台本地登录、管理员与管理员组管理、版本化 API 权限目录、操作日志和登录日志页面/API；新增 root 初始化和日志清理受控命令。
- API/数据/权限/消息影响：OpenAPI 新增 `/admin/v1/auth`、管理员、管理员组、权限和日志接口；MySQL Ent 新增管理员、组、权限、会话及日志模型；使用多组 RBAC 与 Bearer JWT；不新增消息事件。
- 验证：已生成 Ent 与 admin Wire、生成 OpenAPI TypeScript 客户端；通过后台认证/业务包测试、Go vet、前端 lint/格式/类型/单元测试/生产构建，以及 OpenAPI、文档、流程日志、性能和架构检查。本机未安装 Task，且全量 Go 测试在 Windows 链接阶段超时，未完成完整 `task validate`。
- 流程日志与性能影响：写操作记录脱敏审计数据，登录成功/失败/登出记录登录日志；新增管理列表与日志查询后应在外部 MySQL 环境记录分页 P95。
- 风险和回滚：需先显式运行 MySQL 迁移并受控初始化 root；回滚应用前保留审计表，管理员与会话数据不自动回退，root 密码可通过受控 bootstrap 流程重新初始化。

## [2026-07-30] 平台基础设施 — MySQL 与直连 RabbitMQ

- 需求/业务域编号：PLATFORM-001
- 变更范围：关系数据库统一切换为 MySQL 8.0；移除 Outbox、PostgreSQL 和项目内全部 Docker 构建/编排文件；Worker 改为直接消费 RabbitMQ。
- API/数据/权限/消息影响：健康检查契约与匿名访问不变；删除 `OutboxEvent`，保留 `ProcessedMessage` 的 `consumer + message_id` 幂等约束；业务事务提交后可直接通过 publisher confirm 发布 RabbitMQ 事件。
- 验证：已执行 Ent/Wire 生成、Go 格式与静态校验、后端/前端测试、OpenAPI、README、流程日志、性能和架构校验；当前工作站未安装 Task，故以 `Taskfile.yml` 对应原生命令完成等价验证。外部集成依赖仅在 `RUN_INTEGRATION=1` 时通过 `task integration:test` 验证。
- 流程日志与性能影响：发布确认失败必须记录结构化错误、事件 ID、类型和关联 ID，并增加失败指标；性能记录继续覆盖 Worker 重试、DLQ 和消费延迟。
- 风险和回滚：数据库事务与直接发布不具原子性，发布失败可能丢失异步事件且不会回滚已提交业务；如需可靠投递，必须新建 ADR 后恢复 Outbox 或采用其他可靠投递方案。回滚时恢复上一应用版本和对应数据库迁移，不自动重放缺失事件。
