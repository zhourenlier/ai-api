# HTTP 响应与参数绑定工具 (`server/pkg/httpx`)

- `response.go`：统一响应信封 `{ code, message, data, requestId }`、状态码输出与上下文键。
- `bind.go`：领域无关的纯 HTTP 参数解析（`RequestID`、`ParsePathID`、`RequirePositivePathID`、`ParsePage`、`ParseOptNonNegativeInt`、`ParseOptBool`）与泛型分页响应结构 `PageResponse[T]`。
- `subrequest.go`：内存聚合查询子请求的已验主体复用上下文。
