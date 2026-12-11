# Admin API Client

此包是 Admin 应用唯一允许执行 HTTP 请求的位置，以本地 `file:packages/api-client` 依赖解析为 `@project/api-client`。

允许内容：OpenAPI 生成类型、实例化请求客户端、响应 envelope 处理、请求 ID 和类型化错误。

禁止事项：业务页面、Vue/Pinia 依赖、跨应用导入、硬编码 Token、全局可变 API 地址或手写业务 DTO。

维护方式：仅从 Admin 根目录生成 `src/generated.ts`；手写包装层只能引用生成的 `components`、`operations` 类型，并由本应用测试验证。
