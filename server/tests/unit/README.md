# 后端单元测试

仅测试可公开导入的基础包和纯逻辑。禁止导入 `services/*/internal`，禁止连接外部基础设施。


## ARCH-REF-001 维护说明

transaction_test.go 检查五类 Provider 在事务连接内访问和提交/回滚；worker_test.go 用真实 Consumer.Run 检查幂等与确认顺序；repository_mapping_test.go 在临时目录编译原始转换源码与集中夹具。测试替身不会连接数据库或 RabbitMQ。
