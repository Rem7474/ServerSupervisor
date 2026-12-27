-- What an agent reports about the apt repositories of its machine that cannot
-- be relied on. No row = unknown (the agent does not report it); an empty list
-- = every repository is fine.
CREATE TABLE IF NOT EXISTS apt_repository_health (
    host_id    VARCHAR(64) PRIMARY KEY REFERENCES hosts(id) ON DELETE CASCADE,
    problems   JSONB NOT NULL DEFAULT '[]'::jsonb,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
