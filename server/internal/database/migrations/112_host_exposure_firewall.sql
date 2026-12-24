-- Input filtering of the host itself (nftables or iptables summary) reported
-- with the exposure posture.
ALTER TABLE host_exposure_state ADD COLUMN IF NOT EXISTS host_firewall JSONB;
