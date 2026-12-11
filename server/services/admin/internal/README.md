# 管理 API 内部实现

仅供管理 API 使用。保持 `server → api/router → api/v1 → biz → repository → data` 单向依赖。`server` 仅创建 Gin engine 和服务级鉴权中间件；关键写操作由模块 Handler 调用审计 Usecase。禁止 `handler`、`service` 和万能业务对象目录。
