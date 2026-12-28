-- Alert rules on UPS: source 'ups' and its scope ({"ups_id": "..."}; NULL or
-- JSON null = every UPS).
ALTER TABLE alert_rules ADD COLUMN IF NOT EXISTS ups_scope JSONB;

ALTER TABLE alert_rules DROP CONSTRAINT IF EXISTS chk_alert_rules_source_type;
ALTER TABLE alert_rules
    ADD CONSTRAINT chk_alert_rules_source_type
    CHECK (source_type IN ('agent', 'proxmox', 'synthetic', 'docker', 'ups'))
    NOT VALID;
ALTER TABLE alert_rules VALIDATE CONSTRAINT chk_alert_rules_source_type;
