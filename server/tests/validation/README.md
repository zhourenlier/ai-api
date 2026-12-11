# 后端校验脚本

存放后端架构、格式、生成代码、业务函数中文注释和交付门禁脚本。当前还包含 Go 导入图/Operate 事务检查、Gin/OpenAPI 结构化契约比较和高置信密钥扫描。Go 单文件校验器使用 `//go:build ignore` 避免污染 `go test ./...`，由 Taskfile 通过 `go run` 执行。脚本不得修改业务源码；新增脚本必须接入 `Taskfile.yml` 并同步维护说明。


## ARCH-REF-001 维护说明

导入图检查覆盖 Worker 管线的 Data/Ent/HTTP 禁止依赖，AST 检查 Operate 的 WithTransactionProviders 回调及其 WithTx 工厂绑定。流程日志检查跟随新的 consumer 包。
