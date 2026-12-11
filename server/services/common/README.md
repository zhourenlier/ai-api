# 公共 HTTP 服务能力

`common` 为 HTTP 进程提供可通过 Wire 注入的健康检查与通用 Gin 中间件能力。

允许：无业务语义的健康信息、请求追踪、访问日志、CORS 和 HTTP 审计挂钩。禁止：注册业务路由、依赖 api/admin/worker、访问数据层或 Ent、承载业务鉴权规则。新增能力必须放入独立模块文件、加入 `ProviderSet`，并同步架构校验与测试。
