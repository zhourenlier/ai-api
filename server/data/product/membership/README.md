# 产品子库会员与授权数据访问层（`data/product/membership`）

## 职责说明

封装单个产品子库中会员域两张表的数据访问能力：
- `user_memberships`（用户实时会员状态表：`status=1` 永久会员，`status=0` 结合 `expire_at > NOW()` 判定定期会员，版本 `1~4`，保留等级 `level`）；
- `membership_grants`（会员套餐版本授权记录账本表：来源 `1=订单 / 2=管理员`，支撑叠加顺延、惰性降级与退款无损回收）。

## 依赖边界与禁止事项

- 仅依赖 `data/product/ent`、`server/model` 与 Go 标准库，禁止反向导入 `data/product`、`services/*` 或 HTTP 框架。
