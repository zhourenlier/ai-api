# 管理 API 路由

仅组织路由组、鉴权中间件与模块 Handler 注册。允许依赖 `api/v1` 和 Gin；禁止访问 Biz、Repository、数据层或 Ent。路由路径、方法和权限码必须与 OpenAPI 保持一致。
