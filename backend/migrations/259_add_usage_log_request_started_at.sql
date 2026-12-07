-- 记录请求到达本系统的时间（网关入口），用于分析首字前的等待。
ALTER TABLE usage_logs ADD COLUMN IF NOT EXISTS request_started_at timestamptz;
