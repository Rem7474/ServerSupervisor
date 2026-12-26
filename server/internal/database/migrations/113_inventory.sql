-- Inventory of installed versions, pushed by agents (or read from the Proxmox
-- API for a node). A target is what an inventory describes: a supervised host,
-- a Proxmox node, or a standalone machine whose agent only sends its inventory
-- and has no row in hosts. For a host, the target id is the host id.
CREATE TABLE IF NOT EXISTS inventory_targets (
    id              VARCHAR(64) PRIMARY KEY,
    kind            VARCHAR(16) NOT NULL CHECK (kind IN ('host', 'standalone', 'proxmox_node')),
    name            VARCHAR(255) NOT NULL,
    host_id         VARCHAR(64) UNIQUE REFERENCES hosts(id) ON DELETE CASCADE,
    proxmox_node_id UUID UNIQUE REFERENCES proxmox_nodes(id) ON DELETE CASCADE,
    -- Set by a manual revocation: the agent may not fetch a new token by itself.
    enroll_blocked  BOOLEAN NOT NULL DEFAULT FALSE,
    agent_version   VARCHAR(64) NOT NULL DEFAULT '',
    created_by      VARCHAR(255) NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK ((kind = 'host') = (host_id IS NOT NULL)),
    CHECK ((kind = 'proxmox_node') = (proxmox_node_id IS NOT NULL))
);

-- "ssi_<id>_<secret>": only the public prefix and a SHA-256 are stored. The
-- token opens POST /api/agent/inventory for its own target and nothing else.
CREATE TABLE IF NOT EXISTS inventory_tokens (
    id           BIGSERIAL PRIMARY KEY,
    target_id    VARCHAR(64) NOT NULL REFERENCES inventory_targets(id) ON DELETE CASCADE,
    prefix       VARCHAR(32) NOT NULL UNIQUE,
    token_hash   CHAR(64) NOT NULL,
    created_by   VARCHAR(255) NOT NULL DEFAULT '',
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_used_at TIMESTAMPTZ,
    last_used_ip VARCHAR(45) NOT NULL DEFAULT '',
    revoked_at   TIMESTAMPTZ
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_inventory_tokens_active
    ON inventory_tokens (target_id) WHERE revoked_at IS NULL;

-- Last reading of each part of the inventory. When it fails, status and reason
-- change but the components stay: they are then shown as "last known", dated by
-- last_ok_at, never as current.
CREATE TABLE IF NOT EXISTS inventory_sections (
    target_id    VARCHAR(64) NOT NULL REFERENCES inventory_targets(id) ON DELETE CASCADE,
    name         VARCHAR(32) NOT NULL,
    status       VARCHAR(16) NOT NULL CHECK (status IN ('ok', 'unknown', 'not_applicable')),
    reason       VARCHAR(256) NOT NULL DEFAULT '',
    source       VARCHAR(256) NOT NULL DEFAULT '',
    details      JSONB NOT NULL DEFAULT '{}'::jsonb,
    collected_at TIMESTAMPTZ NOT NULL,
    received_at  TIMESTAMPTZ NOT NULL,
    last_ok_at   TIMESTAMPTZ,
    PRIMARY KEY (target_id, name)
);

CREATE TABLE IF NOT EXISTS inventory_components (
    id                 BIGSERIAL PRIMARY KEY,
    target_id          VARCHAR(64) NOT NULL REFERENCES inventory_targets(id) ON DELETE CASCADE,
    section            VARCHAR(32) NOT NULL,
    kind               VARCHAR(24) NOT NULL,
    scope              VARCHAR(256) NOT NULL DEFAULT '',
    name               VARCHAR(256) NOT NULL,
    arch               VARCHAR(32) NOT NULL DEFAULT '',
    version            VARCHAR(256), -- NULL = unknown, see unknown_reason
    unknown_reason     VARCHAR(256) NOT NULL DEFAULT '',
    installed_version  VARCHAR(256) NOT NULL DEFAULT '', -- security_update only
    image              VARCHAR(512) NOT NULL DEFAULT '',
    tag                VARCHAR(256) NOT NULL DEFAULT '',
    digest             VARCHAR(256) NOT NULL DEFAULT '',
    last_known_version VARCHAR(256),
    last_known_at      TIMESTAMPTZ,
    first_seen_at      TIMESTAMPTZ NOT NULL,
    changed_at         TIMESTAMPTZ NOT NULL,
    UNIQUE (target_id, kind, scope, name, arch)
);
CREATE INDEX IF NOT EXISTS idx_inventory_components_name ON inventory_components (lower(name) text_pattern_ops);

CREATE TABLE IF NOT EXISTS inventory_changes (
    id          BIGSERIAL PRIMARY KEY,
    target_id   VARCHAR(64) NOT NULL REFERENCES inventory_targets(id) ON DELETE CASCADE,
    change      VARCHAR(16) NOT NULL CHECK (change IN ('added', 'removed', 'updated', 'unknown', 'known')),
    kind        VARCHAR(24) NOT NULL,
    scope       VARCHAR(256) NOT NULL DEFAULT '',
    name        VARCHAR(256) NOT NULL,
    old_version VARCHAR(256),
    new_version VARCHAR(256),
    old_tag     VARCHAR(256) NOT NULL DEFAULT '',
    new_tag     VARCHAR(256) NOT NULL DEFAULT '',
    old_digest  VARCHAR(256) NOT NULL DEFAULT '',
    new_digest  VARCHAR(256) NOT NULL DEFAULT '',
    reason      VARCHAR(256) NOT NULL DEFAULT '',
    detected_at TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_inventory_changes_detected ON inventory_changes (detected_at);
CREATE INDEX IF NOT EXISTS idx_inventory_changes_target ON inventory_changes (target_id, id DESC);
