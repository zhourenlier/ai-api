# Client Source

This directory implements the Web application's private API client.

- Allowed: generated contract types and the small typed wrapper that consumes them.
- Forbidden: direct UI code, Admin endpoints, or manually duplicated OpenAPI entity and request types.
- Maintenance: `generated.ts` is regenerated only from `server/third_party/openapi/openapi.yaml`; edit wrapper behavior in `index.ts` and cover it with this application's tests.

## ARCH-REF-001 维护说明

index.ts 只维护兼容出口；types.ts 是由 generated.ts 派生的类型；errors.ts 定义本应用错误；transport.ts 处理 HTTP/envelope；client.ts 描述端点。禁止跨应用导入及手改 generated.ts。修改传输逻辑需运行本应用 API Client 回归测试和契约检查。
