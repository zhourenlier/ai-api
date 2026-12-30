# 专项领域开发规则索引

本目录存放按业务领域拆分的专项工程设计规范，与顶层 `AGENTS.md`（红线总纲）、`OPS_DEVELOPMENT_RULES.md`（工程阶段细则）及 `docs/AI_PITFALLS.md`（实战反例防呆库）共同构成完整开发规范体系，避免将高密度领域细节全部堆砌到单一根文件中。

## 已归档专项规则清单

| 规则文件 | 适用业务域 | 核心约束摘要 |
| --- | --- | --- |
| [payment-and-ledger.md](file:///e:/wwwroot/zhourenlier/new/docs/rules/payment-and-ledger.md) | 订单、优惠券、会员授权、支付宝/微信支付网关、会员积分账本及所有高增长流水表 | 整数定点金额/积分、两阶段状态机与失败回退/Worker 对账、幂等三件套（`idempotency_key` + 渠道流水唯一索引 + `clientRequestId`）、Webhook `200`/`500` 响应区分与验签防重放、外呼 SSRF 防护、密钥 `AES-GCM` + `hasXxx` 脱敏回显、异步自愈三件套与高增长表分区/保留期治理 |

## 维护边界

- 凡跨多个功能模块复用的领域级铁律（如资金账务、多端鉴权、高增长表容量），应沉淀至本目录独立 `.md` 文件并在上表登记；
- 单一功能特有的业务参数与接口表结构，仍归档于 `docs/features/<domain>.md`。
