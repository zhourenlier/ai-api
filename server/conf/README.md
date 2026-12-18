# 配置模块 (`server/conf`)

## 职责

统一加载、填充默认值并校验全服务共享的配置对象，通过 `NewConfig` 与 `ProviderConfSet` 向各进程注入。

## 文件划分

- `config.go`：根配置结构 `Configs`、命令行与环境变量加载入口、服务/队列/Outbox 默认值填充。
- `product_config.go`：多产品分库配置结构（`default` + `overrides`）、`product_key` 白名单校验、参数继承解析、DSN 构造与脱敏。

## 依赖边界与禁止事项

- 仅依赖标准库、Viper 与 Wire，禁止依赖任何业务服务、数据层或 Ent。
- 真实配置文件与密钥严禁提交至仓库；输出日志或错误前必须经 `SanitizeDSN` 脱敏。
