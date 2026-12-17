-- Hourly rollup of web_log_requests, one row per (hour, host, source).
-- Fed by the web-logs-rollup background job; read by the hourly timeseries so
-- long windows do not rescan the raw request table.
CREATE TABLE IF NOT EXISTS web_log_hourly (
    bucket      timestamptz NOT NULL,
    host_id     varchar(64) NOT NULL,
    source      text        NOT NULL,
    requests    bigint      NOT NULL DEFAULT 0,
    bytes       bigint      NOT NULL DEFAULT 0,
    status_2xx  bigint      NOT NULL DEFAULT 0,
    status_3xx  bigint      NOT NULL DEFAULT 0,
    status_4xx  bigint      NOT NULL DEFAULT 0,
    status_5xx  bigint      NOT NULL DEFAULT 0,
    suspicious  bigint      NOT NULL DEFAULT 0,
    blocked     bigint      NOT NULL DEFAULT 0,
    PRIMARY KEY (bucket, host_id, source)
);
