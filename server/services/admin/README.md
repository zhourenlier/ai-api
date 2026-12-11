# 管理 API 服务

管理 API 默认监听 `:8001`。HTTP 调用链为 `cmd → internal/server → api/router → api/v1 → internal/biz → internal/repository → data/pkg`；关键写操作必须产生审计事件，不得与用户 API 共用进程或导入其内部包。
