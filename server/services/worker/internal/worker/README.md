# Worker 应用层

提供 RabbitMQ Consumer、精确事件 Handler 注册表、成功后幂等标记、确认式重试、DLQ 和优雅关闭。未知/非法/永久失败事件直接进入 DLQ；可重试失败达到上限后进入 DLQ；只有处理器成功后才写入 `consumer + message_id` 并 ACK。

每个 Handler 必须声明唯一事件类型，并以事件 `message_id` 保证自身副作用幂等。新增正式事件时注册真实 Handler 并同步消息契约、集成测试和流程指标；当前空注册表会按约定将所有未知事件送入 DLQ。

允许放置：应用工厂、消费循环和生命周期管理。禁止放置：Wire 组合根、HTTP Handler、事件表调度器。维护时同步更新测试与 `docs/CHANGELOG.md`。


## ARCH-REF-001 维护说明

本目录只装配配置、数据、消息客户端、注册表、consumer.Consumer 及关闭回调。事件处理与确认策略在本服务 consumer 包维护。
