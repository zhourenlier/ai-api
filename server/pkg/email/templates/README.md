# pkg/email/templates

本目录存放系统内置的默认 HTML 邮件模板（按邮件场景 `<scene>.html` 命名，编译时通过 `embed.FS` 自动打包）。

## 模板清单

- `login.html`：邮箱登录 / 自动注册验证码邮件模板（对应场景 `login`）。
- `bind.html`：个人中心首次绑定 / 覆盖换绑邮箱验证码邮件模板（对应场景 `bind`）。

## 自定义修改方式

1. **直接修改源码默认模板**：编辑本目录下 `login.html` / `bind.html` 即可生效。
2. **线上免编译热覆盖**：在 `config.yaml` 中配置 `email.template_dir` 指向外部模板目录（例如 `deploy/templates/email`），并在该目录放置同名 `login.html` 或 `bind.html`；渲染时优先加载外部目录文件，缺失时自动回退内置模板。
3. **自定义邮件主题**：在模板文件第一行使用注释 `<!-- subject: 【{{.BrandName}}】自定义主题：{{.Code}} -->` 即可动态渲染主题。

## 可用模板变量

| 变量名 | 含义 | 示例 |
| --- | --- | --- |
| `{{.BrandName}}` | 品牌/应用名称（取 `email.brand_name`，留空则自动提取 `smtp.from` 显示名） | `哔哔工具` |
| `{{.ProductKey}}` | 子产品标识 | `test` |
| `{{.Scene}}` | 邮件场景代码 | `login` / `bind` |
| `{{.ActionText}}` | 中文操作描述 | `登录验证` / `绑定邮箱验证` |
| `{{.Code}}` | 验证码 | `123456` |
| `{{.ExpireMinutes}}` | 有效分钟数 | `10` |
| `{{.Email}}` | 收件人邮箱 | `user@example.com` |
| `{{.Year}}` | 当前年份 | `2026` |
