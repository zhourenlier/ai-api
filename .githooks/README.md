# Git Hooks

此目录存放可选的本地 Git Hook。安装后，提交前 Hook 优先执行 `task validate`，未安装 `task` CLI 的环境自动回退执行等效的 `node scripts/validate.mjs`。不要在 Hook 中加入网络发布或自动修改业务文件的操作。
