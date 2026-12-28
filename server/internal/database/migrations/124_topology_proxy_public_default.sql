-- The access list of a proxy host may keep its domains to the local network.
ALTER TABLE npm_proxy_hosts ADD COLUMN local_only boolean NOT NULL DEFAULT false;

-- A domain the proxy serves is open to the Internet unless someone says otherwise.
-- false was the default, not an answer: every map takes the new one. The date moves
-- so that a page opened before cannot write the old value back.
ALTER TABLE network_topology_config ALTER COLUMN proxy_public SET DEFAULT true;
UPDATE network_topology_config SET proxy_public = true, updated_at = NOW() WHERE NOT proxy_public;
