# Common 服务内部实现 (`server/services/common/internal`)

## 职责

聚合 `services/common` 的私有分层实现：`server`（Gin 引擎装配）、`biz`（回调与公共网关用例编排）、`repository`（主库支付账号与产品子库订单事务仓储封装）。
