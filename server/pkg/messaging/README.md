# RabbitMQ 消息基础设施

提供 topic exchange、deferred publisher confirm、确认式重试、持久化 dead 队列和消费 QoS。发布与重试保留消息 ID、事件类型、关联 ID、时间戳和原始 headers，并通过可替换 Transport 与可注入计数指标测试失败路径。消息业务语义属于服务 Biz；本包只处理传输和连接生命周期。

业务事务提交后才能调用发布器。发布确认失败由本包记录结构化错误、指标和消息上下文，调用方仍负责业务级处置；不得回滚已提交事务或伪造客户端失败。若需要可靠投递，先通过 ADR 批准方案。

禁止放置：业务 Handler、数据库 Repository 和基础设施启动脚本。消息契约变更同步更新 OpenAPI（如适用）、测试及 `docs/CHANGELOG.md`。


## ARCH-REF-001 维护说明

event.go 维护稳定事件 envelope；client.go 负责发布/重试的确认、日志与指标；headers.go 负责重试头；transport.go 管理连接、拓扑与消费通道；provider.go 仅聚合 Wire。维护时运行集中消息与 Worker 时序测试，不能修改确认后 ACK 的约束。
