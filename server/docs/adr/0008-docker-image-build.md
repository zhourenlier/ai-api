# ADR 0008：应用容器镜像构建规范、外部托管基础设施与测试服打包脚本

- 状态：Accepted（修订早期“仓库不包含任何 Dockerfile”的限制，完整保留基础设施外部托管、禁自动迁移与禁密钥入镜原则）
- 日期：2026-12-30

## 背景

项目早期为了杜绝在仓库混入本地数据库容器编排或误提交环境启动脚本，在规范与架构门禁中一刀切禁止了 `Dockerfile`。随着后端扩展为 4 个常驻服务（`api`、`admin`、`common`、`worker`）与多个运维 CLI（`migrate`、`seed`、`outbox`），前端拆分为完全物理隔离的 `apps/admin` 与 `apps/web`，在 Linux 测试服上需要标准化、可复现的容器镜像构建方式，以消除手工编译环境和依赖差异。

## 决策

1. **基础设施 100% 外部托管（严禁编排基础设施容器）**：
   - PostgreSQL（主库及各产品子库）、Redis、RabbitMQ 全部由外部运维环境或云服务提供；
   - 仓库内**严禁**存放任何编排 PostgreSQL、MySQL、Redis、RabbitMQ 等有状态基础设施的 `docker-compose.yml` / `compose.yaml` 文件，由 `server/tests/validation/check-postgres-architecture.mjs` 强制阻断。
2. **后端多阶段安全镜像规范**：
   - 编译阶段采用固定版本的 `golang:1.24-alpine`，以 `CGO_ENABLED=0 GOOS=linux` 编译静态二进制并通过 `-ldflags="-s -w"` 裁剪符号；
   - 运行时阶段基于极简 `alpine` 安装 `ca-certificates`（支撑支付宝/微信/OAuth/云存储 HTTPS 校验）与 `tzdata`（支撑 `Asia/Shanghai` 统计时区），以**非 root 用户**运行并保证 `/tmp` 目录可写；
   - **`atlas` CLI 运行时分层依赖**：`cmd/migrate` 以及 `worker`（后台新建产品异步建库 `Provisioner`）在运行时均依赖 `pkg/atlasmigrate` 调用外部 `atlas` CLI 并向 `/tmp/atlas-migrations-*` 释放内嵌版本化 SQL；因此包含 `worker` 或 `migrate` 的镜像目标必须内置固定版本的 `/usr/local/bin/atlas`，纯 HTTP 服务（`api`/`admin`/`common`）可按需复用统一镜像或使用不含 `atlas` 的精简目标。
3. **前端双应用物理隔离镜像规范**：
   - 严格保持 `frontend/apps/admin` 与 `frontend/apps/web` 的完全物理隔离，各自维护独立构建上下文与 Dockerfile（`node:22-alpine` 执行 `npm ci` + 构建 → `nginx:stable-alpine` 静态托管与 SPA 回退）；
   - `apps/web` 仅定位为 dev/test 联调沙盒，生产构建默认保留 `dev-gate.ts` 403 拦截保护，测试服如需访问须显式传入测试构建模式。
4. **严禁进程或容器启动时自动迁移**：
   - 所有常驻服务容器（`api`、`admin`、`common`、`worker`）的 `ENTRYPOINT`/`CMD` 只允许直接启动对应单一应用进程，**严禁**在启动入口中自动串联 `migrate` 或 `seed`；
   - 数据库表结构迁移仅允许通过显式 `migrate` CLI 或手动执行**一次性迁移容器**（`docker run --rm ... migrate --scope=master|products|all --config ...`）受控完成。
5. **严禁真实配置与密钥打入镜像**：
   - 每个镜像构建上下文根目录必须存在 `.dockerignore`，强制排除 `**/config.yaml`、`*.pem`、`*.key`、`.env*`、`.git`、`**/node_modules`、`**/dist`、`**/coverage`；
   - 真实 `config.yaml`、RSA 私钥等敏感文件在容器运行时统一通过只读卷挂载（`:ro`）或外部环境变量注入。
6. **Linux 测试服打包脚本边界（暂不含发布流程）**：
   - 仓库提供纯本地镜像构建脚本（供 Linux 测试服直接执行打包，支持指定镜像 Tag、仅构建指定组件及可选 `docker save` 归档）；
   - **明确排除范围**：不包含镜像仓库自动推送、CI/CD 发布流水线、远程 SSH 部署、容器编排启停、K8s 清单或线上发布回滚流程。

## 备选方案对比

1. **继续完全禁止 Dockerfile，仅靠宿主机手工 `go build` / `npm build`**：多服务与 `atlas` CLI 版本在测试服上容易漂移，排查环境差异成本高。
2. **在仓库内置全套 Docker Compose（含 PG/Redis/RabbitMQ）与远程自动发布脚本**：与“基础设施全部外部托管”的运维边界冲突，且过早绑定发布拓扑增加维护负担。

## 影响、风险与回滚

- **影响**：同步更新 `AGENTS.md`、`OPS_DEVELOPMENT_RULES.md`、`README.md`、`server/deploy/README.md`、`docs/AI_PITFALLS.md` 与 `check-postgres-architecture.mjs`；具体 Dockerfile 与打包脚本将在序号 21（`DOCKER-BUILD-001`）按本 ADR 实施。
- **风险**：若漏配 `.dockerignore` 或误把 `config.yaml` 拷入镜像将造成配置泄露；已通过 `check-postgres-architecture.mjs` 静态检查与 `check-secrets.mjs` 双重门禁兜底。
- **回滚**：本 ADR 不影响现有二进制直接运行方式，应用仍可脱离容器直接以原生二进制启动。
