# 后端服务 (`server`)

单一 Go Module，采用 **控制面主库 + 按产品独立分库（PostgreSQL）+ RabbitMQ 双队列 + 主库失败兜底 Outbox** 架构。开发前请先阅读根目录 `AGENTS.md`、`OPS_DEVELOPMENT_RULES.md` 以及本目录下 `docs/`（含 ADR 0001~0003）。

## 进程与命令总览

| 入口 | 职责 | 启动 / 执行命令 |
| --- | --- | --- |
| `services/api/cmd/server` | 用户端业务 HTTP API（默认 `:8000`） | `go -C server run ./services/api/cmd/server --config deploy/configs/config.yaml` |
| `services/admin/cmd/server` | 平台管理后台 HTTP API（默认 `:8001`） | `go -C server run ./services/admin/cmd/server --config deploy/configs/config.yaml` |
| `services/worker/cmd/worker` | 双队列消费 + Outbox 补发 + 每周一清理 | `go -C server run ./services/worker/cmd/worker --config deploy/configs/config.yaml` |
| `cmd/migrate` | 显式 PostgreSQL Ent 表结构迁移 | `go -C server run ./cmd/migrate --config deploy/configs/config.yaml --scope=master\|products\|all` |
| `cmd/seed` | 幂等同步权限目录、默认超管与 `test` 产品 | `go -C server run ./cmd/seed --config deploy/configs/config.yaml` |
| `cmd/outbox` | 主库 Outbox 统计、死信重放与手动清理 | `go -C server run ./cmd/outbox <stats\|requeue\|purge> --config deploy/configs/config.yaml` |
| `services/admin/cmd/bootstrap` | 生产受控初始化唯一 root（密码 ≥ 12 位） | `go -C server run ./services/admin/cmd/bootstrap --config deploy/configs/config.yaml` |
| `services/admin/cmd/purge-logs` | 清理超保留期的管理员操作/登录日志 | `go -C server run ./services/admin/cmd/purge-logs --config deploy/configs/config.yaml` |

> 配置文件默认读取 `server/deploy/configs/config.yaml`（可复制 `deploy/configs/config.example.yaml` 修改，受 `.gitignore` 忽略），也可通过 `--config` 参数或 `CONFIG_FILE` 环境变量指定。

---

## 常用开发与运维指令

### 1. 首次初始化环境

```bash
# 1) 复制样例配置并填入真实 PostgreSQL / RabbitMQ 地址（注意密码中的 @ 需 URL 编码为 %40）
# 2) 确保 PostgreSQL 已存在主库（默认 project_master）
# 3) 迁移主库表结构
go -C server run ./cmd/migrate --config deploy/configs/config.yaml --scope=master

# 4) 幂等写入权限目录、默认超级管理员与默认 test 产品（自动创建 project_test 并迁移）
go -C server run ./cmd/seed --config deploy/configs/config.yaml
```

### 2. 更新主库或子产品数据结构标准流程

1. **编辑 Schema**：
   - 主库表修改 `data/default/ent/schema/`；
   - 产品子库公共表修改 `data/product/ent/schema/`（新列建议带 `Default` 或 `Optional().Nillable()` 保持向后兼容）。
2. **重新生成 Ent 代码**：
   ```bash
   task ent:generate:master   # 或 go -C server generate ./data/default/ent
   task ent:generate:product  # 或 go -C server generate ./data/product/ent
   ```
   > 修改产品子库结构后，请同步递增 `data/product/data.go` 中的 `ProductSchemaVersion`。
3. **执行受控表结构迁移**：
   ```bash
   # 主库迁移
   go -C server run ./cmd/migrate --config deploy/configs/config.yaml --scope=master

   # 先灰度升级单个产品子库（例如 test）
   go -C server run ./cmd/migrate --config deploy/configs/config.yaml --scope=products --product=test

   # 升级全部已就绪产品子库（已建库产品只升结构，找不到库直接报错，绝不建空库）
   go -C server run ./cmd/migrate --config deploy/configs/config.yaml --scope=products
   ```
4. **若本次变更涉及新增后台权限码**：在 `services/admin/model/permissions.go` 补充权限码后执行：
   ```bash
   go -C server run ./cmd/seed --config deploy/configs/config.yaml
   ```

### 3. 依赖注入（Wire）与 Outbox 运维

```bash
# 修改任意 ProviderSet 或构造函数签名后重新生成 wire_gen.go
task wire:generate

# 查看主库 Outbox 待发送与死信统计
go -C server run ./cmd/outbox stats --config deploy/configs/config.yaml

# 将全部 dead 记录重置为 pending 重新补发（也支持 --id=<id> 或 --product-id=<id>）
go -C server run ./cmd/outbox requeue --all-dead --config deploy/configs/config.yaml

# 手动分批清理超过保留期的已发送 Outbox 记录
go -C server run ./cmd/outbox purge --config deploy/configs/config.yaml
```

### 4. 测试与代码门禁验证

```bash
go -C server test ./...          # 运行全量单元测试与契约测试
task server:check                # 运行格式、vet、Ent、PostgreSQL 架构、边界、全仓中文注释、代码规模、契约与密钥门禁
task validate                    # 运行前后端全量发布门禁
```
