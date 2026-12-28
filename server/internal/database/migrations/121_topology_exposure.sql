-- proxy_public: the reverse proxy is open to the Internet, and so is every domain it serves.
-- forward_auth: the proxy host hands authentication over to an external service.
ALTER TABLE network_topology_config ADD COLUMN IF NOT EXISTS proxy_public boolean NOT NULL DEFAULT false;
ALTER TABLE npm_proxy_hosts ADD COLUMN IF NOT EXISTS forward_auth boolean NOT NULL DEFAULT false;
