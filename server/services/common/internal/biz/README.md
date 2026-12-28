# Common 业务编排层 (`server/services/common/internal/biz`)

## 职责

承接第三方支付/退款 Webhook 验签、幂等入账、跨渠道重复付款防护与事件发布编排；严禁直接依赖 `gin`、`net/http`、`data/*` 或 Ent。
