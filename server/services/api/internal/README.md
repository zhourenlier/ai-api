# 用户 API 内部实现

仅供用户 API 服务使用。`server` 只创建 Gin engine 并挂载中间件；未来业务按 `biz → repository → data` 创建模块。当前仅有公共健康检查，`biz` 与 `repository` 只保留边界 README，不得创建伪造模块或 `service` 目录。
