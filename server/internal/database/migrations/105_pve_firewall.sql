-- Proxmox VE firewall configuration, read through the PVE API.
--
-- pve_firewall_snapshots keeps the latest copy of each scope (datacenter, a
-- node, one guest). scope_ref is '' for the datacenter, the node name for a
-- node, and "<node>/<vmid>" for a guest. data holds the normalized snapshot;
-- hash is its fingerprint, so an unchanged firewall costs one comparison.
--
-- access_status separates "the firewall is off" from "the token cannot read
-- it": 'ok', 'forbidden' (HTTP 401/403) or 'error' (anything else). Only 'ok'
-- rows carry meaningful data; for the others data keeps the last good copy.
CREATE TABLE IF NOT EXISTS pve_firewall_snapshots (
    connection_id uuid NOT NULL REFERENCES proxmox_connections(id) ON DELETE CASCADE,
    scope_kind    text NOT NULL CHECK (scope_kind IN ('cluster', 'node', 'lxc', 'qemu')),
    scope_ref     text NOT NULL DEFAULT '',
    data          jsonb NOT NULL DEFAULT '{}'::jsonb,
    hash          text NOT NULL DEFAULT '',
    access_status text NOT NULL DEFAULT 'ok' CHECK (access_status IN ('ok', 'forbidden', 'error')),
    access_error  text NOT NULL DEFAULT '',
    fetched_at    timestamptz NOT NULL DEFAULT now(),
    changed_at    timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (connection_id, scope_kind, scope_ref)
);

-- One row per observed change of a scope's configuration. diff is the list of
-- semantic changes between old_hash and new_hash.
CREATE TABLE IF NOT EXISTS pve_firewall_changes (
    id            bigserial PRIMARY KEY,
    connection_id uuid NOT NULL REFERENCES proxmox_connections(id) ON DELETE CASCADE,
    scope_kind    text NOT NULL,
    scope_ref     text NOT NULL DEFAULT '',
    old_hash      text NOT NULL,
    new_hash      text NOT NULL,
    diff          jsonb NOT NULL DEFAULT '[]'::jsonb,
    changed_at    timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_pve_firewall_changes_conn_time
    ON pve_firewall_changes (connection_id, changed_at DESC);
