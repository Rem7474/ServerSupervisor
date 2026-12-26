-- Authorizations given to an MCP client (Claude) to read the inventory.
-- Codes and tokens are stored as keyed hashes only; the key lives in the
-- environment (OAUTH_TOKEN_KEY), so a copy of this database opens nothing.

-- Explicit right to authorize a client, given account by account: no role
-- implies it, not even admin.
ALTER TABLE users ADD COLUMN IF NOT EXISTS can_authorize_mcp BOOLEAN NOT NULL DEFAULT FALSE;

-- One row per authorization the consent page granted and the client redeemed.
CREATE TABLE IF NOT EXISTS oauth_grants (
    id                 UUID PRIMARY KEY,
    user_id            BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    client_id          VARCHAR(512) NOT NULL,
    client_name        VARCHAR(128) NOT NULL,
    redirect_host      VARCHAR(255) NOT NULL,
    scope              VARCHAR(255) NOT NULL,
    resource           VARCHAR(512) NOT NULL,
    created_at         TIMESTAMPTZ NOT NULL,
    expires_at         TIMESTAMPTZ NOT NULL,
    last_used_at       TIMESTAMPTZ,
    last_used_ip       VARCHAR(45) NOT NULL DEFAULT '',
    expiry_notified_at TIMESTAMPTZ,
    revoked_at         TIMESTAMPTZ,
    revoke_reason      VARCHAR(32) NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_oauth_grants_user ON oauth_grants (user_id);

-- A request waiting on the consent page, then the single-use code it yields.
CREATE TABLE IF NOT EXISTS oauth_auth_requests (
    id              VARCHAR(64) PRIMARY KEY,
    client_id       VARCHAR(512) NOT NULL,
    client_name     VARCHAR(128) NOT NULL,
    redirect_uri    VARCHAR(1024) NOT NULL,
    state           TEXT NOT NULL DEFAULT '',
    code_challenge  VARCHAR(128) NOT NULL,
    scope           VARCHAR(255) NOT NULL,
    resource        VARCHAR(512) NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL,
    expires_at      TIMESTAMPTZ NOT NULL,
    user_id         BIGINT REFERENCES users(id) ON DELETE CASCADE,
    decided_at      TIMESTAMPTZ, -- approved (code_prefix set) or denied
    code_prefix     VARCHAR(32) UNIQUE,
    code_hash       CHAR(64),
    code_expires_at TIMESTAMPTZ,
    redeemed_at     TIMESTAMPTZ,
    grant_id        UUID REFERENCES oauth_grants(id) ON DELETE SET NULL
);
CREATE INDEX IF NOT EXISTS idx_oauth_auth_requests_expires ON oauth_auth_requests (expires_at);

-- Used refresh tokens stay until they expire: presenting one again is how a
-- stolen token is noticed.
CREATE TABLE IF NOT EXISTS oauth_refresh_tokens (
    id           BIGSERIAL PRIMARY KEY,
    grant_id     UUID NOT NULL REFERENCES oauth_grants(id) ON DELETE CASCADE,
    prefix       VARCHAR(32) NOT NULL UNIQUE,
    token_hash   CHAR(64) NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL,
    expires_at   TIMESTAMPTZ NOT NULL,
    used_at      TIMESTAMPTZ,
    successor_id BIGINT REFERENCES oauth_refresh_tokens(id) ON DELETE SET NULL
);
CREATE INDEX IF NOT EXISTS idx_oauth_refresh_tokens_grant ON oauth_refresh_tokens (grant_id);
CREATE INDEX IF NOT EXISTS idx_oauth_refresh_tokens_successor ON oauth_refresh_tokens (successor_id);

CREATE TABLE IF NOT EXISTS oauth_access_tokens (
    id         BIGSERIAL PRIMARY KEY,
    grant_id   UUID NOT NULL REFERENCES oauth_grants(id) ON DELETE CASCADE,
    prefix     VARCHAR(32) NOT NULL UNIQUE,
    token_hash CHAR(64) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_oauth_access_tokens_grant ON oauth_access_tokens (grant_id);
CREATE INDEX IF NOT EXISTS idx_oauth_access_tokens_expires ON oauth_access_tokens (expires_at);
