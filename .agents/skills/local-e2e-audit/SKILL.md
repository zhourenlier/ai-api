---
name: local-e2e-audit
description: >-
  本项目专用的本地全链路真实测试与深度诊断技能。每当用户说“测试”、“跑一下测试”、“本地测一下”、“验证修改”、“本地联调”或要求检查性能/慢 SQL/内存泄漏时触发。自动完成：识别本次代码改动 → 迁移并启动本地环境（Admin/API/Worker）→ 模拟真实请求与异步消费跑通功能 → 审计结构化日志、PostgreSQL 执行计划与慢 SQL、内存与 Goroutine 泄漏及并发竞争 → 清理测试进程并输出结构化诊断反馈报告。
---

# 本地全链路真实测试与性能/慢 SQL/内存泄漏审计指南

本技能用于 `e:\wwwroot\zhourenlier\new` 项目（Go + Ent + PostgreSQL 双库 + Redis + RabbitMQ + Worker + Vue 3 双端）。每当用户发起“测试”相关指令时，**严格按以下 6 个阶段依次执行**，最终输出可落地的整合诊断报告。

> **安全与红线约束**
> - 严禁在终端输出或报告中打印 `server/deploy/configs/config.yaml` 中的真实数据库密码、Redis 密码、RabbitMQ 密码或 JWT 密钥。
> - 一次性测试脚本与临时配置必须写入当前会话的 `<Artifact Directory Path>/scratch/`，严禁污染项目源码目录或修改已跟踪的业务文件。
> - Windows PowerShell 5.1 写 UTF-8 文件必须使用 `[System.IO.File]::WriteAllText(..., (New-Object System.Text.UTF8Encoding($false)))`，禁止用默认 ANSI 编码的 `Set-Content` 写 YAML。

---

## 阶段 1：识别本次改动范围与测试矩阵

1. 执行 `git status --short` 与 `git diff --stat`（必要时查看关键文件 diff），明确本次修改涉及的：
   - **数据模型**：主库 `data/default` 或产品子库 `data/product` 是否有新增/变更 Schema。
   - **HTTP 接口**：`services/api`（`:8000`）与 `services/admin`（`:8001`）新增或修改的路由、Header（如 `X-Product-Key`、`X-Device-Code`、`Authorization`）与 RBAC 权限码。
   - **异步链路**：`pkg/messaging` 新增事件类型、`services/worker` 消费处理器及目标队列（`platform` / `product`）。
   - **前端变更**：`frontend/apps/admin` 或 `frontend/apps/web` 是否有接口或页面改动。
2. 列出本次端到端测试必须覆盖的用例矩阵：
   - **正向闭环**：完整走通“写入 → 异步 MQ/Worker 消费 → 查询回显”的真实链路。
   - **边界与安全**：缺失必填 Header、非法参数、未授权/跨产品 Token、受保护资源删除（如 `409`）。
   - **幂等与并发**：重复消息/重复请求校验（如 PV/UV、唯一约束、分布式锁）。

---

## 阶段 2：本地环境迁移与服务启动

1. **检查本地配置**：确认 `server/deploy/configs/config.yaml` 存在（仅检查端口、前缀与启停开关，不打印密码）。
2. **按需执行迁移与种子**：
   - 若本次涉及 Schema 或权限目录变更，执行：
     - `go -C server run ./cmd/migrate --scope=all`
     - `go -C server run ./cmd/seed`
3. **启动本地后台服务**（使用 `run_command` 且 `IsDaemon: true`）：
   - Admin 服务：`go -C server run ./services/admin/cmd/server`
   - User API 服务：`go -C server run ./services/api/cmd/server`
   - Worker 服务：按涉及队列启动（例如 `go -C server run ./services/worker/cmd/worker -queue=all` 或 `-queue=product -concurrency=2`）。
4. **就绪探测**：轮询 `http://127.0.0.1:8001/admin/v1/health` 与 `http://127.0.0.1:8000/api/v1/health` 返回 `200 OK`，并通过 `manage_task` 检查 Worker 日志出现 `worker dependencies ready` 且无启动报错。

---

## 阶段 3：模拟真实端到端功能跑通

1. 在 `<Artifact Directory Path>/scratch/` 下编写一次性 Go 验证脚本（通过 `go -C server run <scratch>/e2e_test.go` 运行，直接复用项目 `conf` 与 `pkg/auth`）。
2. 模拟真实客户端与后台管理员行为：
   - 管理员真实登录获取 Bearer Token（本地默认种子账号 `admin` / `123456`）。
   - 调用真实 HTTP 接口覆盖阶段 1 列出的全部正向、边界、异常与幂等用例。
   - 对异步接口，轮询真实查询接口或数据库确认 Worker 已成功消费并落盘（验证 RabbitMQ 投递正常，且主库 `outbox_events` 无意外堆积）。
3. 额外执行一轮短时并发/循环压测（例如 20~50 次并发请求），用于暴露并发锁竞争、连接池瓶颈、延迟毛刺与内存增长趋势。

---

## 阶段 4：SQL 性能与慢 SQL 深度审计

连接本地真实 PostgreSQL（主库 `project_master` 与产品子库 `project_test`），执行以下专项检查：

1. **执行计划审计（`EXPLAIN (ANALYZE, BUFFERS)`）**：
   - 提取本次新增/修改的 `data/default` 与 `data/product` 核心查询与写入 SQL（列表分页、统计聚合、条件查询、Upsert）。
   - 在真实库上运行 `EXPLAIN (ANALYZE, BUFFERS)`，重点排查：
     - **全表扫描（`Seq Scan`）**：在业务大表（日志、明细、订单、用户等）上是否缺失或未命中复合索引。
     - **无索引排序（`Sort` / `External Merge`）**：`ORDER BY` 是否与复合索引前缀/方向匹配。
     - **深度分页与回表**：是否存在大 `OFFSET` 扫描或不必要的全列查询。
     - **N+1 查询**：检查 `repository` / `biz` / `worker` 循环中是否存在逐条查库，必须改为批量 `IN` 查询或单次聚合。
2. **慢 SQL 与事务健康度检查**：
   - 检查 `pg_stat_activity`：是否存在 `state = 'idle in transaction'`（事务未提交/未回滚泄漏）或超长执行查询。
   - 若 PostgreSQL 已启用 `pg_stat_statements`，按 `mean_exec_time` / `total_exec_time` 抽查本次测试触发的 Top 慢 SQL。
   - 检查写入事务粒度：确认网络 I/O（如 RabbitMQ Publish、Redis、外部 HTTP）未被包在数据库事务内。

---

## 阶段 5：日志健康度、内存泄漏与并发安全审计

1. **服务运行日志审计**：
   - 使用 `manage_task` 读取 `admin`、`api`、`worker` 三个进程的完整运行日志。
   - 逐项核查：
     - 是否存在未预期的 `ERROR` / `WARN`、panic 堆栈、反序列化失败或连接重连告警。
     - 结构化 JSON 日志是否齐全包含 `request_id`、`product_id`、`action`、`result`、`code`、`duration_ms`（消息链路含 `message_id`、`queue`、`event_type`）。
     - 统计各接口/消息处理的 `duration_ms` 分布，标注超过 `100ms` 的慢请求。
2. **并发竞争与内存/资源泄漏排查**：
   - 对受影响的单元测试运行竞态检测：`go -C server test -race -count=1 ./tests/unit/...`。
   - 对本次新增/修改的 Go 与 Vue/TS 代码进行泄漏静态与动态审计：
     - **无界内存增长**：本地内存 `map`/`slice` 缓存是否设容量上限（LRU）与过期清理？
     - **Goroutine 与定时器泄漏**：启动的 goroutine 是否有明确的 `ctx.Done()` 退出路径？`time.Ticker` / `time.Timer` 是否调用 `Stop()`？
     - **IO/连接句柄泄漏**：`sql.Rows`、`sql.Conn`、`http.Response.Body`、Redis/MQ 资源是否均有 `defer Close()`？
     - **连接池与缓存生命周期**：`ProductDBManager` 连接池是否复用、淘汰是否带宽限期、`Evict` 是否同步失效 Redis？
     - **前端泄漏（若涉及前端改动）**：`setInterval`/`setTimeout`/`watch`/事件监听是否在 `onUnmounted` 清理？
   - 在压力循环脚本前后打印 `runtime.NumGoroutine()` 与 `runtime.ReadMemStats`（`HeapAlloc`、`HeapObjects`、`NumGC`），验证压测后 Goroutine 数量回归平稳、堆内存无持续单调上涨。

---

## 阶段 6：清理环境并输出整合反馈报告

1. **强制清理现场**：
   - 调用 `manage_task`（`kill`）停止本次测试启动的全部后台 `admin`、`api`、`worker` 进程，释放本地端口。
   - 如有需要，提示用户测试写入了哪些测试数据（如临时渠道/测试设备码）以及是否需要清理。
2. **输出结构化整合反馈报告**（结论前置、带文件路径链接与量化数据，**必须包含以下 6 个板块与标准汇总表格**）：

   - **一、测试结果总览（汇总统计表格）**：
     | 维度 | 总项数 | 通过 | 失败 / 告警 | 结论 |
     | --- | :---: | :---: | :---: | --- |
     | 功能 / API 端到端用例 | N | N | 0 | 通过 / 存在失败 |
     | 异步 MQ / Worker 消费链路 | N | N | 0 | 通过 / 异常 |
     | 并发与竞态检测 (`-race`) | N | N | 0 | 无竞态 / 存在风险 |
     | SQL 执行计划与慢查询审计 | N | N | 0 | 命中索引 / 存在慢 SQL |
     | 运行日志与内存/协程泄漏 | N | N | 0 | 健康 / 存在告警 |

   - **二、测试功能与 API 覆盖明细表**（覆盖本次改动涉及的所有功能点、HTTP API 与 Worker 消费动作）：
     | 编号 | 所属模块 / 进程 | 功能 / API 路径（含方法） | 测试场景（正向 / 边界 / 幂等） | 预期结果 | 实际结果 & 状态码 | 耗时 (`ms`) | 状态 |
     | :---: | --- | --- | --- | --- | --- | :---: | :---: |
     | 1 | `api` / `admin` / `worker` | 如 `POST /api/v1/events/report` | 场景简述 | 如 `202 Accepted` | 如 `202 OK` | `12` | PASS / FAIL |

   - **三、运行日志审计**：
     - 汇总 `admin`、`api`、`worker` 三个进程的 `ERROR` / `WARN` 条数、慢请求（`duration_ms > 100ms`）列表、必需结构化字段（`request_id`/`product_id`/`code`/`duration_ms`/`message_id`）合规性及敏感信息脱敏情况。

   - **四、SQL 性能与慢 SQL 分析（汇总表 + 关键证据）**：
     | 序号 | 所属库与表 | 核心 SQL 场景 | 扫描方式 (`EXPLAIN`) | 命中索引 | 实测耗时 (`ms`) | 风险评级 |
     | :---: | --- | --- | --- | --- | :---: | :---: |
     | 1 | `project_test.source_event_logs` | 按 `device_code` 查轨迹 | `Index Scan` / `Seq Scan` | 索引名 | `0.45` | 正常 / P1 |
     - 补充说明：N+1 检查结果、`pg_stat_activity` 长事务/连接数检查结果及事务内网络 I/O 审计结论。

   - **五、内存与并发泄漏排查**：
     - 列出 `go test -race` 结果、压测前后 `Goroutine` 数与 `HeapAlloc` 对比、无界缓存/定时器/连接/句柄关闭的静态审查结论（以及前端定时器/监听器清理情况，如涉及前端改动）。

   - **六、问题清单与后续建议（按 P0 / P1 / P2 分级）**：
     | 级别 | 问题 / 优化项 | 涉及文件位置 | 风险影响 | 具体修改与后续建议 |
     | :---: | --- | --- | --- | --- |
     | P0/P1/P2 | 问题描述 | `[file.go](file:///...)` | 影响说明 | 可直接落地的修复或演进建议 |
     - 若未发现严重缺陷，仍需给出明确的**健康结论**及面向生产流量增长的**中长期演进建议**（如索引维护、分区/归档策略、连接池容量核算、压测基线补充等）。
