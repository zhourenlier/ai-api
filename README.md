# 项目骨架

这是一个文档先行的前后端分离单仓库。服务端包含用户 API 与管理 API；前端包含资源完全隔离的 Admin 与 Web 两个应用，全部调用以 `server/third_party/openapi/openapi.yaml` 为唯一契约。

## 开发流程

1. 阅读 `OPS_DEVELOPMENT_RULES.md`、全局文档以及对应的 `server/docs`、`frontend/docs`。
2. 在 `server` 中维护 Go 服务，只显式使用外部 MySQL 8.0 和 RabbitMQ 配置。
3. 分别在 `frontend/apps/admin`、`frontend/apps/web` 中安装依赖和启动应用；禁止从前端根目录安装共享 workspace。
4. Admin 与 Web 分别生成并校验自己的私有 `@project/api-client`，不得跨应用引用资源。
5. 安装 Task 后运行 `task validate` 执行统一校验。

仓库不提交真实配置、密钥、依赖目录、构建产物或 Docker/Compose 文件。核心变更必须同步需求、契约影响、前后端文档、测试、流程日志、性能分析和 `docs/CHANGELOG.md`。
