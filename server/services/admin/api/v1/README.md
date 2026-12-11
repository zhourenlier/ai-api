# 管理 API 模块 Handler

每个模块一个 `XxxServer`，只绑定显式请求 DTO、读取鉴权上下文、经窄 Usecase 接口调用领域能力，并将 `services/admin/model` 转换为显式响应 DTO。`api.go` 仅聚合 Servers 与 ProviderSet，禁止直接访问具体 Biz、Repository、数据层或 Ent Client，也禁止用 `gin.H` 代替业务响应模型。
