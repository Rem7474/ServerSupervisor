-- Pull requests of the GitHub repositories the owner tracks. Every text comes
-- from GitHub and its contributors: it is untrusted and shown as plain text.
-- The credentials (private_key, token) are never returned by the API.
CREATE TABLE IF NOT EXISTS git_accounts (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name              VARCHAR(120) NOT NULL,
    kind              VARCHAR(16)  NOT NULL CHECK (kind IN ('github_app', 'token')),
    platform          VARCHAR(16)  NOT NULL DEFAULT 'github',
    base_url          VARCHAR(255) NOT NULL DEFAULT 'https://github.com',
    app_id            BIGINT       NOT NULL DEFAULT 0,
    app_slug          VARCHAR(120) NOT NULL DEFAULT '',
    private_key       TEXT         NOT NULL DEFAULT '',
    installation_id   BIGINT       NOT NULL DEFAULT 0, -- 0: not installed
    token             TEXT         NOT NULL DEFAULT '',
    last_error_reason VARCHAR(32)  NOT NULL DEFAULT '',
    last_error_at     TIMESTAMPTZ,
    last_success_at   TIMESTAMPTZ,
    created_at        TIMESTAMPTZ  NOT NULL DEFAULT now()
);

-- A tracked repository. One without an account is public and read anonymously.
CREATE TABLE IF NOT EXISTS git_repositories (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    account_id        UUID REFERENCES git_accounts(id) ON DELETE CASCADE,
    owner             VARCHAR(100) NOT NULL,
    name              VARCHAR(100) NOT NULL,
    private           BOOLEAN      NOT NULL,
    claude_visible    BOOLEAN      NOT NULL DEFAULT FALSE,
    alerts_state      VARCHAR(16)  NOT NULL DEFAULT 'unknown'
        CHECK (alerts_state IN ('active', 'disabled', 'refused', 'unknown')),
    last_read_at      TIMESTAMPTZ, -- last successful read of the pull requests
    last_error_reason VARCHAR(32)  NOT NULL DEFAULT '',
    last_error_at     TIMESTAMPTZ,
    created_at        TIMESTAMPTZ  NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_git_repositories_name ON git_repositories (lower(owner), lower(name));
CREATE INDEX IF NOT EXISTS idx_git_repositories_account ON git_repositories (account_id);

CREATE TABLE IF NOT EXISTS git_pull_requests (
    id             BIGSERIAL PRIMARY KEY,
    repository_id  UUID         NOT NULL REFERENCES git_repositories(id) ON DELETE CASCADE,
    number         INT          NOT NULL,
    title          TEXT         NOT NULL,
    author         VARCHAR(100) NOT NULL DEFAULT '',
    author_is_bot  BOOLEAN      NOT NULL DEFAULT FALSE,
    base_ref       VARCHAR(255) NOT NULL DEFAULT '',
    head_ref       VARCHAR(255) NOT NULL DEFAULT '',
    head_sha       VARCHAR(64)  NOT NULL DEFAULT '',
    draft          BOOLEAN      NOT NULL DEFAULT FALSE,
    ci_state       VARCHAR(16)  NOT NULL DEFAULT 'unknown',
    mergeable      VARCHAR(16)  NOT NULL DEFAULT 'unknown',
    body           TEXT         NOT NULL DEFAULT '',
    body_truncated BOOLEAN      NOT NULL DEFAULT FALSE,
    state          VARCHAR(8)   NOT NULL DEFAULT 'open' CHECK (state IN ('open', 'closed', 'merged')),
    -- not_applicable: not a dependency update; not_read: its packages could not all be read.
    updates_read   VARCHAR(16)  NOT NULL DEFAULT 'not_applicable',
    created_at     TIMESTAMPTZ  NOT NULL,
    updated_at     TIMESTAMPTZ  NOT NULL,
    closed_at      TIMESTAMPTZ,
    UNIQUE (repository_id, number)
);

CREATE TABLE IF NOT EXISTS git_pr_updates (
    id              BIGSERIAL PRIMARY KEY,
    pull_request_id BIGINT       NOT NULL REFERENCES git_pull_requests(id) ON DELETE CASCADE,
    ecosystem       VARCHAR(32)  NOT NULL DEFAULT '',
    package         VARCHAR(255) NOT NULL,
    from_version    VARCHAR(120) NOT NULL DEFAULT '',
    to_version      VARCHAR(120) NOT NULL DEFAULT '',
    scope           VARCHAR(16)  NOT NULL DEFAULT 'unknown'
);
CREATE INDEX IF NOT EXISTS idx_git_pr_updates_pr ON git_pr_updates (pull_request_id);

-- Open Dependabot alerts, replaced at each successful read.
CREATE TABLE IF NOT EXISTS git_alerts (
    id               BIGSERIAL PRIMARY KEY,
    repository_id    UUID         NOT NULL REFERENCES git_repositories(id) ON DELETE CASCADE,
    number           INT          NOT NULL,
    ecosystem        VARCHAR(32)  NOT NULL DEFAULT '',
    package          VARCHAR(255) NOT NULL,
    manifest_path    VARCHAR(500) NOT NULL DEFAULT '',
    scope            VARCHAR(16)  NOT NULL DEFAULT '',
    severity         VARCHAR(16)  NOT NULL DEFAULT '',
    identifiers      TEXT[]       NOT NULL DEFAULT '{}',
    summary          TEXT         NOT NULL DEFAULT '',
    vulnerable_range VARCHAR(255) NOT NULL DEFAULT '',
    fixed_version    VARCHAR(120) NOT NULL DEFAULT '',
    created_at       TIMESTAMPTZ  NOT NULL,
    UNIQUE (repository_id, number)
);
