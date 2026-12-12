-- Network exposure posture reported by agents (collect_exposure).
--
-- host_listeners: last known listening sockets per host. The set is replaced
-- on every report, but first_seen survives for a socket that stays open, which
-- is what lets a *new* listener be told apart from a long-standing one.
CREATE TABLE IF NOT EXISTS host_listeners (
    host_id    VARCHAR(64) NOT NULL REFERENCES hosts(id) ON DELETE CASCADE,
    proto      VARCHAR(8)  NOT NULL,
    bind_ip    TEXT        NOT NULL,
    port       INTEGER     NOT NULL,
    pid        INTEGER     NOT NULL DEFAULT 0,
    process    TEXT        NOT NULL DEFAULT '',
    scope      VARCHAR(16) NOT NULL,
    first_seen TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_seen  TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (host_id, proto, bind_ip, port)
);

-- host_exposure_state: one row per host (upserted like apt_status) holding the
-- non-listener parts of the report.
CREATE TABLE IF NOT EXISTS host_exposure_state (
    host_id       VARCHAR(64) PRIMARY KEY REFERENCES hosts(id) ON DELETE CASCADE,
    truncated     BOOLEAN     NOT NULL DEFAULT FALSE,
    docker_daemon JSONB,
    sshd          JSONB,
    collected_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- host_exposure_findings: findings derived from the state above. A finding is
-- identified by (host, rule, subject) — e.g. one sensitive_port_exposed per
-- exposed port — and is resolved automatically when its condition disappears.
-- Acknowledgement (with a mandatory reason) silences alerting but keeps the
-- finding visible.
CREATE TABLE IF NOT EXISTS host_exposure_findings (
    id              BIGSERIAL PRIMARY KEY,
    host_id         VARCHAR(64) NOT NULL REFERENCES hosts(id) ON DELETE CASCADE,
    rule_key        VARCHAR(64) NOT NULL,
    subject         TEXT        NOT NULL DEFAULT '',
    severity        VARCHAR(16) NOT NULL CHECK (severity IN ('critical', 'high', 'medium', 'low')),
    evidence        JSONB       NOT NULL DEFAULT '{}'::jsonb,
    first_seen      TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_seen       TIMESTAMPTZ NOT NULL DEFAULT now(),
    resolved_at     TIMESTAMPTZ,
    acknowledged_by TEXT,
    acknowledged_at TIMESTAMPTZ,
    ack_reason      TEXT,
    UNIQUE (host_id, rule_key, subject)
);

CREATE INDEX IF NOT EXISTS idx_host_exposure_findings_open
    ON host_exposure_findings (host_id) WHERE resolved_at IS NULL;
