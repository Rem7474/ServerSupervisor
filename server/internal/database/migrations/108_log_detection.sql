-- Log-based detection: a rule is a LogsQL filter counted per host over a
-- trailing window. Counts are refreshed by a background job; alert rules read
-- them through the metric "log_detection:<key>".
CREATE TABLE IF NOT EXISTS log_detection_rules (
    key            VARCHAR(64) PRIMARY KEY,
    name           VARCHAR(255) NOT NULL,
    description    TEXT NOT NULL DEFAULT '',
    query          TEXT NOT NULL,
    window_seconds INTEGER NOT NULL CHECK (window_seconds BETWEEN 60 AND 86400),
    enabled        BOOLEAN NOT NULL DEFAULT TRUE,
    builtin        BOOLEAN NOT NULL DEFAULT FALSE,
    last_evaluated_at TIMESTAMPTZ,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS log_detection_counts (
    rule_key     VARCHAR(64) NOT NULL REFERENCES log_detection_rules(key) ON DELETE CASCADE,
    host_id      VARCHAR(64) NOT NULL REFERENCES hosts(id) ON DELETE CASCADE,
    count        BIGINT NOT NULL,
    evaluated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (rule_key, host_id)
);

INSERT INTO log_detection_rules (key, name, description, query, window_seconds, builtin) VALUES
 ('ssh_root_login', 'Connexion SSH root réussie', 'Une session SSH a été ouverte avec le compte root.',
  'ident:="sshd" "Accepted" "for root"', 300, TRUE),
 ('ssh_failure_burst', 'Échecs d''authentification SSH', 'Mots de passe refusés ou utilisateurs inconnus sur sshd.',
  'ident:="sshd" ("Failed password" OR "Invalid user")', 300, TRUE),
 ('sudo_denied', 'Refus sudo', 'Échec d''authentification sudo ou compte absent de sudoers.',
  'ident:="sudo" ("incorrect password attempts" OR "NOT in sudoers")', 900, TRUE),
 ('agent_restart', 'Redémarrage de l''agent', 'Le service de l''agent a été démarré ou arrêté.',
  'unit:="serversupervisor-agent.service" ident:="systemd" ("Started" OR "Stopped")', 900, TRUE)
ON CONFLICT (key) DO NOTHING;
