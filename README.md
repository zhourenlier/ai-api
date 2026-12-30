# 项目骨架

这是一个文档先行的多产品分库前后端分离单仓库。服务端包含用户 API（`api`）、管理 API（`admin`）与异步消费进程（`worker`）；前端包含物理完全隔离的 Admin（管理后台）与 Web（**仅限 dev/test 环境访问的多子产品通用开发联调沙盒**，默认 `test`，通过 URL `?product_key=<key>` 接收一次即缓存至浏览器供后续页面直接使用），全部接口以 `server/third_party/openapi/openapi.yaml` 为唯一契约。

## 核心架构约定

1. 开发前先阅读 `AGENTS.md`、`OPS_DEVELOPMENT_RULES.md` 及 `server/docs/`、`frontend/docs/`。
2. 关系数据库统一使用外部运维提供的 **PostgreSQL**（`pgx/v5/stdlib` + Ent `dialect.Postgres`），缓存与分布式锁使用 **Redis**（经 `server/pkg/redisx` 统一封装），消息队列使用 **RabbitMQ**；上述基础设施全部由外部运维环境提供（仓库允许构建无状态应用容器镜像，但严禁编排基础设施容器、严禁容器启动自动迁移、严禁将真实配置与密钥打入镜像，详见 ADR 0008）。
3. 数据库命名统一由 `data.db_prefix`（默认 `project_`）控制：主库为 `<db_prefix>master`（如 `project_master`），每个产品独立子库为 `<db_prefix><product_key>`（如 `project_test`）。
4. 前端双应用（`frontend/apps/admin`、`frontend/apps/web`）完全隔离，分别安装依赖、生成各自私有 `@project/api-client` 并独立运行，禁止跨应用导入或手写 `fetch`/`axios`。
5. 仓库不提交真实配置（`config.yaml`）、密钥、依赖目录或构建产物；核心变更必须同步文档、测试与 `docs/CHANGELOG.md`。

## 全仓常用指令速查

### 1. 数据库迁移与默认数据初始化

```bash
# 仅迁移主库表结构
task migration:run -- --config deploy/configs/config.yaml --scope=master

# 升级全部已就绪产品子库表结构（或加 --product=test 灰度升级单个产品）
task migration:run -- --config deploy/configs/config.yaml --scope=products

# 同时迁移主库 + 全部产品子库
task migration:run -- --config deploy/configs/config.yaml --scope=all

# 幂等同步全量权限目录、root 组、默认超级管理员及默认 test 产品（含建库）
task seed:run -- --config deploy/configs/config.yaml
```

### 2. 服务端启动（更多详见 `server/README.md`）

```bash
task api:run        # 启动用户端 API（默认 :8000）
task admin:run      # 启动管理端 API（默认 :8001）
task worker:run     # 启动异步消费 + Outbox 补发 + 每周清理进程
```

### 3. 前端启动与检查

```bash
task frontend:install     # 分别安装 Admin 与 Web 锁定依赖
task frontend:admin:dev   # 启动管理后台开发服务
task frontend:web:dev     # 启动多子产品联调沙盒 Web（仅限 dev/test 访问，默认 test，支持 ?product_key=xxx）
task frontend:check       # 校验双应用格式、Lint、类型、契约、隔离、代码规模与测试构建
```

### 4. 代码生成与发布前全量门禁

```bash
task ent:generate         # 同时重新生成主库与产品子库 Ent 代码
task wire:generate        # 重新生成 HTTP 服务与管理命令的 Wire 依赖注入代码
task outbox:stats         # 查看主库失败兜底 Outbox 积压与死信统计
task validate             # 提交前运行全量前后端校验门禁
```
