# Common 轻量网页模板 (`server/services/common/templates`)

## 职责

通过 Go `embed.FS` 内嵌公共支付页（收银台与回执页）等跨产品轻量 HTML 模板，不依赖独立前端构建进程；页面内所有数据拉取与支付发起均直接请求 `services/api`。
