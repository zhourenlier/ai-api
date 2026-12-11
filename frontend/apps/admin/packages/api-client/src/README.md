# Admin API Client 源码

`generated.ts` 是唯一 OpenAPI 生成文件，`index.ts` 是稳定的 Admin 传输适配层。

允许内容：生成类型导出、由生成类型派生的输入/输出别名、请求封装和错误类型。

禁止事项：手工复制接口 DTO、Admin 页面逻辑、Token 存储、跨应用类型或修改生成文件。

维护方式：修改契约后运行 `npm run api:generate` 覆盖 `generated.ts`；只评审和手改 `index.ts`。

## ARCH-REF-001 维护说明

index.ts 只维护兼容出口；types.ts 是由 generated.ts 派生的类型；errors.ts 定义本应用错误；transport.ts 处理 HTTP/envelope；client.ts 描述端点。禁止跨应用导入及手改 generated.ts。修改传输逻辑需运行本应用 API Client 回归测试和契约检查。
