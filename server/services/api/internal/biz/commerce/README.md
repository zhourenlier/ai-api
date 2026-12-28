# 用户端商业化业务用例子包（`api/internal/biz/commerce`）

承载用户端公开领券（60s 短 TTL Redis 缓存）、并发防穿透领券/兑券、实时会员双态查询与惰性降级、单套餐试算、创临时单及经 `pkg/paygateway` 校验的优惠券/0元免付用例。
