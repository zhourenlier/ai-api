# 产品子库 Ent 生成目录 (`server/data/product/ent`)

## 职责

存放所有产品子库共享表结构的 Ent 代码生成入口与生成产物。

## 约束

- 仅允许编辑 `schema/` 目录下的表模型定义，再通过 `task ent:generate:product` 重新生成代码。
- 严禁手工修改生成的 Ent 代码文件。
