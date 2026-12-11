# 数据访问层

管理数据库、缓存和仓储基础设施。服务业务层只能通过 Repository 访问数据；不得让 HTTP Handler 直接连接数据库或 Redis。
