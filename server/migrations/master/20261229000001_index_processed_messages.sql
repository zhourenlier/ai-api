-- 主库 processed_messages 补充 processed_at 索引，支撑 Worker 每日 30 天保留期分批清理任务零全表扫描。
CREATE INDEX IF NOT EXISTS "processedmessage_processed_at" ON "processed_messages" ("processed_at");
