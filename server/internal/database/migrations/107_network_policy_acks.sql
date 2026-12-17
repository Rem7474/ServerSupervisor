-- Acknowledgements of network policy compliance findings. The findings
-- themselves are computed on read; only the decision to accept one is stored.

CREATE TABLE IF NOT EXISTS network_policy_acks (
    code       text NOT NULL,
    subject    text NOT NULL,
    reason     text NOT NULL CHECK (btrim(reason) <> ''),
    acked_by   text NOT NULL,
    acked_at   timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (code, subject)
);
