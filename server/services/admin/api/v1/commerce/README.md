# 管理端交易商业化 HTTP 处理器子包（`services/admin/api/v1/commerce`）

## 职责说明

按高内聚子包拆分管理端商业化核心 HTTP 处理器，避免 `services/admin/api/v1` 单目录文件数超限：
- `coupon.go`：优惠券模板 CRUD、定向派发、用户领券明细、单张作废与优惠券使用记录查询；
- `membership.go`：用户会员状态与管理员手动授权/撤销；
- `order.go`：订单中心、临时订单、后台退款、全局支付/退款回调设置与回调通知记录重推。

## 依赖边界与禁止事项

- 仅做 HTTP 请求绑定、产品上下文提取与响应 DTO 转换，严禁直接依赖 `data/*`、Ent 或 `internal/repository`。
