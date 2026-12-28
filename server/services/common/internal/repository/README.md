# Common 仓储层 (`server/services/common/internal/repository`)

## 职责

封装 `services/common` 所需的主库与产品子库数据访问，对外隐藏 Ent 实现细节，并通过 `ProviderSet` 暴露给 Wire 组合根。
