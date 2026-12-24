# 统一短信发送通道包 (`server/pkg/sms`)

## 职责

- 定义全系统统一的底层短信发送接口 `Sender`（方法 `Send(ctx, Message) error`）及标准化消息值对象 `Message`。
- 定义网关错误分类辅助（永久错误 `ErrInvalidMessage` / `ErrProviderRejected` 进 DLQ，瞬时网络或网关错误供 Worker 自动重试）。
- 提供默认日志桩实现 `LogSender`：当前阶段不对接第三方短信服务商 HTTP 接口，而是在 `Send` 方法中以结构化日志输出手机号、业务场景与验证码，便于开发与测试手动拿取。

## 依赖边界与禁止事项

- 仅允许依赖 Go 标准库、`project.com/conf` 与 `project.com/model`，严禁依赖 `data/*`、Ent、`services/*` 或 HTTP 框架。
- 后续对接阿里云、腾讯云、火山引擎等真实短信服务商时，在本目录新增独立文件实现 `Sender` 接口并在 `NewFromConfig` 注册即可。
