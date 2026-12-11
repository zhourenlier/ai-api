# Ent 生成代码目录

`schema/` 是唯一允许手工编辑的模型目录。此目录中由 Ent 生成的 Go 代码不得手改，应通过 `go generate ./data/default/ent` 重新生成。数据模型核心变更同时更新 `docs/CHANGELOG.md`。
