-- The access list of a proxy host may keep its domains to the local network.
ALTER TABLE npm_proxy_hosts ADD COLUMN local_only boolean NOT NULL DEFAULT false;
