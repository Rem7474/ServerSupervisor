-- Security watch: the vulnerabilities a weekly MCP client records, its passes,
-- and the exposure context the owner writes. Every text is untrusted and shown
-- as plain text. An empty version is unknown.
CREATE TABLE IF NOT EXISTS vulnwatch_items (
    id                BIGSERIAL PRIMARY KEY,
    product           VARCHAR(120) NOT NULL,
    -- Lower case, single spaces: how two writes recognise the same product.
    product_key       VARCHAR(120) NOT NULL,
    -- Website, repository... for what is not a supervised machine.
    location          VARCHAR(200) NOT NULL DEFAULT '',
    priority          VARCHAR(2)   NOT NULL CHECK (priority IN ('P0', 'P1', 'P2', 'P3')),
    status            VARCHAR(16)  NOT NULL CHECK (status IN ('open', 'to_check', 'fixed', 'not_affected')),
    status_reason     VARCHAR(500) NOT NULL DEFAULT '',
    installed_version VARCHAR(200) NOT NULL DEFAULT '',
    fixed_version     VARCHAR(200) NOT NULL DEFAULT '',
    action            TEXT         NOT NULL DEFAULT '',
    sources           TEXT[]       NOT NULL DEFAULT '{}',
    first_seen_at     TIMESTAMPTZ  NOT NULL,
    updated_at        TIMESTAMPTZ  NOT NULL, -- last real change
    last_checked_at   TIMESTAMPTZ  NOT NULL, -- last write, even an identical one
    due_from          TIMESTAMPTZ  NOT NULL, -- start of the delay of its priority
    closed_at         TIMESTAMPTZ
);

-- The primary key refuses the same identifier twice for one product.
CREATE TABLE IF NOT EXISTS vulnwatch_identifiers (
    product_key VARCHAR(120) NOT NULL,
    identifier  VARCHAR(64)  NOT NULL, -- upper case: CVE-, GHSA-, PSA-...
    item_id     BIGINT NOT NULL REFERENCES vulnwatch_items(id) ON DELETE CASCADE,
    PRIMARY KEY (product_key, identifier)
);
CREATE INDEX IF NOT EXISTS idx_vulnwatch_identifiers_item ON vulnwatch_identifiers (item_id);

-- A machine of the inventory. Its name stays readable once it is deleted.
CREATE TABLE IF NOT EXISTS vulnwatch_item_targets (
    id                BIGSERIAL PRIMARY KEY,
    item_id           BIGINT NOT NULL REFERENCES vulnwatch_items(id) ON DELETE CASCADE,
    target_id         VARCHAR(64) REFERENCES inventory_targets(id) ON DELETE SET NULL,
    target_name       VARCHAR(255) NOT NULL,
    installed_version VARCHAR(200) NOT NULL DEFAULT '',
    UNIQUE (item_id, target_id)
);

-- One pass per day: recording it again replaces it. The counts are those of
-- that moment; count_p3 includes undetailed_p3, the P3 the pass only counted.
CREATE TABLE IF NOT EXISTS vulnwatch_runs (
    run_date      DATE PRIMARY KEY,
    verdict       VARCHAR(300) NOT NULL,
    unverified    TEXT[] NOT NULL DEFAULT '{}',
    count_p0      INT NOT NULL,
    count_p1      INT NOT NULL,
    count_p2      INT NOT NULL,
    count_p3      INT NOT NULL,
    undetailed_p3 INT NOT NULL DEFAULT 0,
    recorded_at   TIMESTAMPTZ NOT NULL,
    recorded_by   VARCHAR(255) NOT NULL
);

-- Single row, written by the web interface only. The version refuses to
-- overwrite a newer text.
CREATE TABLE IF NOT EXISTS vulnwatch_context (
    id         SMALLINT PRIMARY KEY DEFAULT 1 CHECK (id = 1),
    body       TEXT NOT NULL DEFAULT '',
    version    INT  NOT NULL DEFAULT 0,
    updated_at TIMESTAMPTZ,
    updated_by VARCHAR(255) NOT NULL DEFAULT ''
);
