# 用户 API 路由

仅组织 HTTP 路径、分组和模块 Handler 注册。允许依赖 `api/v1` 与公共 HTTP 能力；禁止访问 Biz、Repository、数据层或 Ent。新增业务模块时在 `v1` 创建同名 Server 并从此处注册。
