# Admin 领域模型

本目录保存管理端各层共享、与 HTTP 和 Ent 无关的领域数据、输入、分页和错误类型。允许 `api/v1`、`internal/biz`、`internal/repository` 与集中测试引用；禁止构造数据库查询、依赖 Gin、Ent 或具体基础设施。模型变更必须同步 OpenAPI、测试和 `docs/CHANGELOG.md`。
