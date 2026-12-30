# 后端部署说明

本目录承载后端应用容器镜像构建文件（如 `Dockerfile`、`.dockerignore`）、Linux 测试服镜像打包脚本、配置样例（`configs/config.example.yaml`）以及与外部运维平台对接的部署说明（详见 `server/docs/adr/0008-docker-image-build.md`）。

允许放置：应用镜像构建文件、纯打包脚本、配置样例、环境变量清单、健康检查与运维说明。PostgreSQL、Redis、RabbitMQ 全部必须由外部运维环境提供。

禁止放置：
1. 基础设施容器编排文件（如包含 PostgreSQL/Redis/RabbitMQ 的 Docker Compose 文件）；
2. 容器启动时自动执行数据库迁移的入口脚本（迁移仅允许显式 `migrate` 命令或一次性迁移容器执行）；
3. 真实生产配置（`config.yaml`）、`.env` 文件或私钥（`*.pem`、`*.key`）等密钥文件，且严禁将其打入任何容器镜像。

变更部署方式时同步更新 `docs/CHANGELOG.md`。
