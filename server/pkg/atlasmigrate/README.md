# Atlas 迁移执行器（`server/pkg/atlasmigrate`）

## 目录职责

本包封装对官方 `ariga.io/atlas-go-sdk/atlasexec` 的受控调用，负责将内嵌于 `server/migrations` 的主库（`master`）与产品子库（`product`）版本化 SQL 迁移目录释放至临时工作区，并调用系统安装的 `atlas` CLI 执行 `atlas migrate apply`。

## 暴露能力

- `ApplyMaster(ctx, dsn)`：对主库执行全部待应用的版本化 SQL 迁移。
- `ApplyProduct(ctx, dsn)`：对单个产品子库执行全部待应用的版本化 SQL 迁移。
- `ApplyEmbedded(ctx, dsn, migrationFS, subDir)`：通用内嵌迁移目录执行入口，支持测试与扩展。
- `ResolveBinary()`：按 `ATLAS_BIN` 环境变量优先、缺省 `PATH` 中的 `atlas` 解析外部 CLI 路径。

## 依赖边界与禁止事项

- 本包位于 `server/pkg/`，仅依赖 Go 标准库、`ariga.io/atlas-go-sdk/atlasexec` 与零业务依赖的 `project.com/migrations`。
- 严禁导入 `data/*`、`services/*` 或 Ent 客户端。
- 严禁在 HTTP 服务启动阶段自动调用，仅允许由 `cmd/migrate`、`cmd/seed` 与 Worker 建库流程显式调用。
