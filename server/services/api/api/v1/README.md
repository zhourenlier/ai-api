# 用户 API 模块 Handler

当前用户端尚无业务接口，因此本目录不创建占位 Server。新增业务时每个模块单独创建 `XxxServer`，仅负责绑定请求、读取上下文和调用 Usecase；`api.go` 仅聚合 Servers 与 ProviderSet。
