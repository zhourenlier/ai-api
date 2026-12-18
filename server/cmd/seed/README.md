# 默认数据幂等迁移命令（`cmd/seed`）

本目录提供可重复执行的默认数据与权限目录幂等初始化入口，用于在表结构迁移后维护系统必需的初始数据。

## 暴露能力

1. **权限目录增量同步**：读取 `services/admin/model.PermissionCatalog` 唯一权限清单，新增或更新主库 `permissions` 表，并自动补授给 `root` 超级管理员组。
2. **默认超级管理员初始化**：在默认管理员不存在时创建并加入 `root` 组（默认 `admin` / `123456`，支持环境变量覆盖）；已存在时**绝不覆盖**现有密码或状态。
3. **默认测试产品初始化（`key=test`）**：确保主库存在 `product_key=test` 的默认产品；当配置了 `provision_source` 时，经 `data/product.Provisioner` 受控创建 `prod_test` 数据库、执行公共表结构迁移并将状态标记为 `ready`。

## 环境变量与参数

- `--config <path>` 或 `CONFIG_FILE`：配置文件路径（默认 `deploy/configs/config.yaml`）。
- `SEED_ADMIN_USERNAME`：默认超级管理员用户名（默认 `admin`）。
- `SEED_ADMIN_PASSWORD`：初次创建时的默认密码（默认 `123456`，仅首次创建生效）。
- `SEED_ADMIN_DISPLAY_NAME`：默认超级管理员展示名（默认 `超级管理员`）。
- `SEED_SKIP_TEST_PRODUCT=true` 或 `--skip-test-product`：跳过默认 `test` 产品创建（生产环境建议开启）。

## 使用方式

```bash
task seed:run
# 或直接执行
go -C server run ./cmd/seed --config deploy/configs/config.yaml
```

## 依赖边界与禁止事项

- 仅允许作为独立 CLI 命令显式执行，严禁在 HTTP 服务或 Worker 启动流程中自动调用。
- 已存在管理员账号时禁止重置密码；已建库产品（`last_migrated_at` 非空）只升级表结构，严禁自动建空库。
