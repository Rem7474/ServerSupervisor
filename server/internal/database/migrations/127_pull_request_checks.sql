-- Examination of pull requests by an MCP client, and the lines of the security
-- watch linked to them. The server never judges security itself.

-- The latest examination of a pull request. It holds for head_sha only.
CREATE TABLE IF NOT EXISTS git_pr_checks (
    pull_request_id BIGINT       PRIMARY KEY REFERENCES git_pull_requests(id) ON DELETE CASCADE,
    head_sha        VARCHAR(64)  NOT NULL,
    result          VARCHAR(16)  NOT NULL CHECK (result IN ('fixes', 'fixes_partly', 'none_found', 'not_verifiable')),
    reason          VARCHAR(500) NOT NULL,
    checked_at      TIMESTAMPTZ  NOT NULL,
    checked_by      VARCHAR(255) NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS vulnwatch_item_prs (
    item_id         BIGINT NOT NULL REFERENCES vulnwatch_items(id) ON DELETE CASCADE,
    pull_request_id BIGINT NOT NULL REFERENCES git_pull_requests(id) ON DELETE CASCADE,
    PRIMARY KEY (item_id, pull_request_id)
);
CREATE INDEX IF NOT EXISTS idx_vulnwatch_item_prs_pr ON vulnwatch_item_prs (pull_request_id);

-- When the current commit of a pull request was first read: since when it can
-- be waiting for an examination.
ALTER TABLE git_pull_requests ADD COLUMN IF NOT EXISTS head_seen_at TIMESTAMPTZ NOT NULL DEFAULT now();
