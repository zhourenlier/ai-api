# 管理 API 仓储

每个文件只定义一个持久化无关的模块 Repository 接口及其实现，并仅组合对应的表级 Provider 或 Operate Provider。实现负责 Ent 与 `services/admin/model` 映射，并把 not found、唯一冲突和非法引用转换为领域错误。`provider.go` 仅聚合 Wire ProviderSet。禁止向 Biz 暴露 Ent Client、实体、事务、Query/Mutation Builder，禁止实现权限、密码或 HTTP 规则。


## ARCH-REF-001 维护说明

实体/输入/分页转换统一放入 mapping.go，错误分类统一放入 errors.go；Provider 与业务编排不得进入纯转换文件。集中映射测试使用临时目录编译原始转换源码与 tests/fixtures 夹具，禁止手写副本或导出测试专用接口。
