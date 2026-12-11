# 默认数据访问层

存放 MySQL/Ent 数据模型的 Repository 与事务封装。业务层只能通过 Repository 访问这里，不得让 HTTP Handler 直接访问。

允许放置：实体 Repository、事务边界和 `ProcessedMessage` 消费幂等记录。`ent/schema/` 是唯一可手改的模型来源。

禁止放置：HTTP、业务编排、可靠投递调度器或非 MySQL 专用实现。数据结构变更须同步更新契约、测试和 `docs/CHANGELOG.md`。


## ARCH-REF-001 维护说明

跨表调用通过 WithTransactionProviders 获取同一 WithTx 的表级 Provider 集合。newTransactionProviders 仅包内可见，禁止在事务回调中引用外部 Data 或自行构造 Provider。新增集合字段时同步事务绑定测试与 AST 门禁。
