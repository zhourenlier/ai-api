# 管理业务 Usecase

每个业务模块定义一个 `XxxUsecase`；`provider.go` 仅聚合 Wire ProviderSet。Usecase 只依赖本服务持久化无关 Repository 接口和 `services/admin/model`，负责规则、权限、密码与审计语义；领域错误不得携带 HTTP 状态。禁止依赖 Gin、HTTP 请求对象、具体 Repository、数据 Provider 或 Ent Client。
