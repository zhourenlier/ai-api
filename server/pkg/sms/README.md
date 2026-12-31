# 统一短信发送通道包 (`server/pkg/sms`)

## 职责

- 定义全系统统一的底层短信发送接口 `Sender`（方法 `Provider() string` 与 `Send(ctx, Message) (SendResult, error)`）及标准化消息与回执值对象 `Message` / `SendResult`。
- 提供结构化错误分级（`GatewayError`、`IsPermanent`、`ExtractErrorMeta`）与隐私脱敏工具（`SanitizeErrorMessage`：强制抹除验证码明文、手机号、URL 凭证参数并截断至 500 字符）。
- 零第三方 SDK 依赖，基于 Go 标准库原生实现三种短信通道驱动：
  - `LogSender`（`log`）：本地结构化日志桩，供开发与测试联调；
  - `AliyunSender`（`aliyun`）：阿里云短信 V3 **`ACS3-HMAC-SHA256`** 原生驱动，支持自动继承一级 `aliyun` AK/SK、清洗国内 `+86` 前缀；
  - `TencentSender`（`tencent`）：腾讯云短信 V3 **`TC3-HMAC-SHA256`** 原生驱动，自动补齐 `+86` E.164 格式并双层校验 `Response.Error` 与 `Response.SendStatusSet[0].Code == "Ok"`。

## 依赖边界与禁止事项

- 仅允许依赖 Go 标准库、`project.com/conf` 与 `project.com/model`，严禁依赖 `data/*`、Ent、`services/*` 或 HTTP 框架。
- 生产环境（`prod` / `production`）强制使用云厂商官方 HTTPS 域名，自动忽略自定义 `endpoint` 覆盖；禁止 30x 自动重定向。
- 单元测试统一集中于 `server/tests/unit/sms_gateway_test.go`，严禁在本目录散落 `*_test.go`。
