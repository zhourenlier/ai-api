# PostgreSQL Ent 表结构迁移命令 (`server/cmd/migrate`)

## 职责

提供显式、受控的主库与多产品子库 PostgreSQL 表结构迁移入口，严禁在 HTTP 服务或 Worker 启动时自动迁移。

## 常用指令

```bash
# 仅迁移主库（如 project_master）
go -C server run ./cmd/migrate --config deploy/configs/config.yaml --scope=master

# 升级全部已就绪产品子库表结构
go -C server run ./cmd/migrate --config deploy/configs/config.yaml --scope=products

# 仅灰度升级指定单个产品子库（例如 test -> project_test）
go -C server run ./cmd/migrate --config deploy/configs/config.yaml --scope=products --product=test

# 仅迁移使用默认公共实例或独立覆盖实例的产品子库
go -C server run ./cmd/migrate --config deploy/configs/config.yaml --scope=products --source=default
go -C server run ./cmd/migrate --config deploy/configs/config.yaml --scope=products --source=override

# 同时迁移主库 + 全部产品子库
go -C server run ./cmd/migrate --config deploy/configs/config.yaml --scope=all
```

也可通过 Task 快捷调用：

```bash
task migration:run -- --config deploy/configs/config.yaml --scope=master
task migration:run -- --config deploy/configs/config.yaml --scope=products --product=test
```

## 安全约束

- 迁移产品子库时必须配置 `data.product.*.provision_source` 高权限账号；连接用完即关。
- 对已建库成功过的产品（主库 `last_migrated_at` 非空），`allowCreateDB` 固定为 `false`：仅升级表结构，找不到库时直接报错，绝不在错配实例上自动新建空库。
- 严禁在迁移代码中执行 `DROP DATABASE`。
