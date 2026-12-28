-- MCP clients that registered themselves (RFC 7591). They are public clients:
-- the row holds what the client declares about itself, and no secret.
CREATE TABLE IF NOT EXISTS oauth_clients (
    client_id     VARCHAR(64) PRIMARY KEY,
    client_name   VARCHAR(128) NOT NULL,
    redirect_uris TEXT[] NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_oauth_clients_created ON oauth_clients (created_at);
CREATE INDEX IF NOT EXISTS idx_oauth_grants_client ON oauth_grants (client_id);
CREATE INDEX IF NOT EXISTS idx_oauth_auth_requests_client ON oauth_auth_requests (client_id);
