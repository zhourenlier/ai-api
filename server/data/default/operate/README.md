# 多表数据操作

此目录只放跨表核心流程的 Provider。Provider 只能组合父目录中的表级 Provider，不得直接构造 Ent 查询。

允许内容：事务协调、跨表操作结果与 ProviderSet。禁止内容：HTTP、Biz 规则和单表查询。


## ARCH-REF-001 维护说明

操作回调只使用 TransactionProviders 集合；禁止从回调访问 p.data。事务提交/回滚仍由 Data.WithTx 统一处理，对外五个操作签名保持原样。
