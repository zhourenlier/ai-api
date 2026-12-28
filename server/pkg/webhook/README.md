# 外部异步 HTTP 回调发信包（`pkg/webhook`）

## 职责说明

提供带超时控制（默认 `<= 5 秒`）、`HMAC-SHA256` 签名（`X-Callback-Signature`）及严格响应验真（要求 `HTTP 200` 且返回 JSON `{"code":0}` 或纯文本 `"SUCCESS"`）的通用外部 Webhook POST 发信能力，同时安全提取对方响应的 `data` 数据集对象供业务合并写回。

## 依赖边界与禁止事项

- 仅依赖 Go 标准库，严禁导入 `data/*`、`services/*` 或 Ent。
