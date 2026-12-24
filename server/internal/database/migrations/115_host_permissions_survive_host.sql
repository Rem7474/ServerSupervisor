-- An account is limited to some hosts by having entries here, and not limited
-- without any. Deleting an entry with its host therefore opened every host to an
-- account that only had that one. Entries outlive their host; they are removed
-- by an administrator (DeleteHostPermission).
ALTER TABLE host_permissions DROP CONSTRAINT IF EXISTS host_permissions_host_id_fkey;
