-- Hourly rollup of web_log_requests per domain and method, one row per
-- (hour, host, source, domain, method). Read by the top-domains table so long
-- windows do not regroup every raw request. Endpoints have no rollup: paths are
-- nearly as varied as the requests themselves.
CREATE TABLE IF NOT EXISTS web_log_domain_hourly (
    bucket      timestamptz NOT NULL,
    host_id     varchar(64) NOT NULL,
    source      text        NOT NULL,
    domain      text        NOT NULL,
    method      text        NOT NULL,
    requests    bigint      NOT NULL DEFAULT 0,
    bytes       bigint      NOT NULL DEFAULT 0,
    status_4xx  bigint      NOT NULL DEFAULT 0,
    status_5xx  bigint      NOT NULL DEFAULT 0,
    PRIMARY KEY (bucket, host_id, source, domain, method)
);
