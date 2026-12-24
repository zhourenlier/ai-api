# sysKey 调试令牌生成命令 (`server/cmd/syskey`)

## 职责

在本地开发与测试环境中，依据配置文件为指定子系统与用户生成一条标准 `Authorization: sysKey <JWT>` 调试请求头，便于 curl/Postman 联调。

## 使用方式

```bash
go -C server run ./cmd/syskey -config deploy/configs/config.yaml -client crm_system -uid 1 -pk test
```

## 依赖边界与禁止事项

- 仅依赖 `conf`、`pkg/internalauth` 与标准库。
- 生产环境（`server.env=prod/production`）启动时强制拒绝执行。
