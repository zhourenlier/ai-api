# API 契约说明

权威契约为 `third_party/openapi/openapi.yaml`。后台管理接口以 Bearer JWT 鉴权，所有响应使用 `code`、`message`、`data`、`requestId`；列表使用 `page`、`pageSize`、`items` 和 `total`。每个 operation 均声明唯一 `operationId`、具体请求/响应 Schema 和适用的 400/401/403/404/409/500 错误；每个权限路由的 `x-permission` 必须与 Gin 注册值一致。

本轮保持路径、方法、HTTP 状态、envelope 和权限码不变，重新生成 `@project/api-client`。结构化契约门禁从 Gin AST 和 OpenAPI YAML 比较路径、方法、Bearer 鉴权、权限及成功响应引用，字符串存在性不再作为契约通过依据。


## ARCH-REF-001 渐进式结构优化

OpenAPI 文件及所有 HTTP/消息结构保持原样，无数据库 Schema、权限或版本变更。内部 Worker 包调整不影响任何外部 API；错误映射仍集中在 Repository 并由原 HTTP 层转换。
