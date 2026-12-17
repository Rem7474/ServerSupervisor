-- When each host last had a log line stored; refreshed by the log detection
-- job and read by the "log_silence_seconds" alert metric.
CREATE TABLE IF NOT EXISTS host_log_activity (
    host_id   VARCHAR(64) PRIMARY KEY REFERENCES hosts(id) ON DELETE CASCADE,
    last_seen TIMESTAMPTZ NOT NULL
);
