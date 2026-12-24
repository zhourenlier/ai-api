# pkg/email

本目录提供全系统统一的邮件验证码下发通道抽象、错误分类与默认日志桩实现。

## 职责与暴露能力

- `sender.go`：定义 `Sender` 统一发送接口、`Message` 标准载荷、`IsPermanent` 错误分类与 `NewFromConfig` 工厂函数，支持 `log` 与 `smtp` 通道。
- `log_sender.go`：默认 `LogSender` 实现，开发联调阶段将邮箱验证码通过结构化日志 `email.code.dispatched` 输出，便于手工拿取。
- `smtp_sender.go`：基于标准库 `crypto/tls` + `net/smtp` 实现的真实 SMTP 发送器，支持 465 隐式 SSL/TLS 与 587 STARTTLS、RFC 2047 中文发件人与主题编码及超时控制。
- `template.go` 与 `templates/`：基于 `embed.FS` + `html/template` 的邮件 HTML 模板引擎，内置 `login.html` / `bind.html` 模板并支持 `email.template_dir` 外部目录热覆盖与首行 `<!-- subject: ... -->` 自定义主题。

## 依赖边界与禁止事项

- 仅允许依赖 Go 标准库、`conf` 与 `model`；
- 严禁依赖 `data/*`、`services/*`、Ent 或 Redis。
