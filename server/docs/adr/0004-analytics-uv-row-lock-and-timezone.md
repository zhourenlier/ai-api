# ADR 0004：推广事件 UV 数据库行锁判重、配置化统计时区与设备平台 os 维度

- 状态：Accepted
- 日期：2026-12-18

## 背景

在推广渠道事件闭环统计（`source_event_logs` / `source_daily_stats`）落地后，第二轮架构复查发现三个正确性与运维风险：

1. **UV 并发判重强依赖 Redis 锁**：每条事件均需申请 Redis `LockSourceEventUV` 分布式锁，Redis 抖动或不可用时消息会反复重试直至进入 DLQ，导致统计链路中断。
2. **自然日切分依赖服务器本地时区**：使用 `time.Local` 计算 `stat_date` 与清理截止日，在默认 UTC 的云主机或容器中会导致每日统计整体偏移 8 小时，且 `stat_date` 以 `varchar(10)` 存储不利于日期类型约束。
3. **明细表缺少操作系统平台维度与清理索引**：排障与设备轨迹分析需要区分 Android/iOS/Harmony/Windows/macOS/Web，且 3 个月清理 SQL 缺少 `created_at` 索引会在末批触发全表主键扫描。

## 决策

1. **去掉 Redis UV 锁，改为数据库单事务固定顺序行锁判重**
   - 保持零新增表，仍在产品子库单事务内按固定顺序执行：
     1. `processed_messages` 幂等标记；
     2. `source_daily_stats` 先执行 `INSERT ... ON CONFLICT (stat_date, source_id, event_type) DO UPDATE SET total_count = total_count + 1`，获取该汇总行排他行锁；
     3. 在 `READ COMMITTED` 下执行 `ExistsInRange` 查询当日是否已有同渠道同事件同设备记录（此时所有前置并发事务均已提交可见）；
     4. 插入 `source_event_logs` 明细（含 `os`）；
     5. 当日首次出现的设备在同一行锁保护下执行 `unique_device_count = unique_device_count + 1`。
   - 渠道白名单缓存仍保留 Redis（失败降级回源数据库），从而使统计消费链路完全摆脱对 Redis 可用性的强依赖。
2. **统计时区配置化与 `stat_date` 升级为 `DATE`**
   - 新增 `analytics.timezone` 配置（默认 `Asia/Shanghai`，内嵌 `time/tzdata`），生产代码经门禁禁止直接使用 `time.Local`。
   - 通过幂等预迁移将 `source_daily_stats.stat_date` 从 `varchar(10)` 转为 PostgreSQL `DATE`，对外 API 仍保持 `YYYY-MM-DD`。
3. **全局 `X-Device-Os` 请求头与 `source_event_logs.os`（日汇总表不拆 os）**
   - 新增整数平台枚举 `0=unknown, 1=android, 2=ios, 3=harmony, 4=windows, 5=macos, 6=web`，缺失或非法值无阻塞归一为 `0`。
   - `os` 仅落盘至 `source_event_logs`（`smallint`）供设备轨迹筛选与展示，`source_daily_stats` 保持按「日期+渠道+事件」聚合。
   - 为 `source_event_logs.created_at` 增加 PostgreSQL **BRIN** 索引，消除 3 个月清理末批全表扫描。

## 后果与演进边界

- 正向收益：Redis 故障不影响 UV 准确性；跨时区部署统计零偏移；清理 SQL 避免亿级大表全扫。
- 代价与监控：同日同渠道同事件的并发写入在汇总行锁上串行排队（单热点上限约数百 TPS），超过 100ms 记录 `source_event.tx.slow` 结构化告警；未来若单一渠道热点成为瓶颈，可平滑升级为 `source_daily_devices` 唯一索引去重表方案。
