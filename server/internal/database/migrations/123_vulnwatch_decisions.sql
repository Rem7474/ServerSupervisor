-- The owner's columns of the security watch: the risk accepted on a line and a
-- comment. Only the web interface writes them; a pass never names them.
ALTER TABLE vulnwatch_items
    ADD COLUMN IF NOT EXISTS risk_accepted_at TIMESTAMPTZ, -- null without a decision
    ADD COLUMN IF NOT EXISTS risk_accepted_by VARCHAR(255) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS risk_reason      VARCHAR(500) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS risk_priority    VARCHAR(2)   NOT NULL DEFAULT '', -- priority at the time of the decision
    ADD COLUMN IF NOT EXISTS risk_review_on   DATE,                             -- optional
    ADD COLUMN IF NOT EXISTS owner_comment    TEXT         NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS owner_updated_at TIMESTAMPTZ;
