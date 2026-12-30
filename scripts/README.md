# 跨前后端一键校验脚本

本目录存放仓库级只读校验入口，与 `Taskfile.yml` 的 `task validate` 保持 1:1 等效，解决 Windows / 新开发机未安装 `go-task` CLI 时无法单命令跑全量门禁的问题。不得放置业务代码、密钥或部署凭据。

## 核心入口

- `node scripts/validate.mjs`：跨平台（Windows / Linux / macOS）零额外 CLI 依赖的一键全量门禁执行器，支持 `--only=docs,server,wire,frontend,test,flow,perf` 分阶段快速验证。
- `powershell -ExecutionPolicy Bypass -File scripts/validate.ps1`：Windows PowerShell 包装入口（本机存在 `task` 时优先调用 `task validate`，否则自动执行 `node scripts/validate.mjs`）。
