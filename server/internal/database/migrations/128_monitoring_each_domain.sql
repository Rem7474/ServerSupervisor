-- A proxy host may serve several domains, each with its own probe and
-- certificate: the link is held by them, with the domain they watch.
-- npm_proxy_hosts.uptime_probe_id and ssl_certificate_id are no longer read.
ALTER TABLE uptime_probes
    ADD COLUMN npm_proxy_host_id UUID REFERENCES npm_proxy_hosts(id) ON DELETE SET NULL,
    ADD COLUMN npm_domain TEXT NOT NULL DEFAULT '';
ALTER TABLE ssl_certificates
    ADD COLUMN npm_proxy_host_id UUID REFERENCES npm_proxy_hosts(id) ON DELETE SET NULL,
    ADD COLUMN npm_domain TEXT NOT NULL DEFAULT '';

UPDATE uptime_probes p SET npm_proxy_host_id = n.id, npm_domain = COALESCE(n.domain_names[1], '')
FROM npm_proxy_hosts n WHERE n.uptime_probe_id = p.id;
UPDATE ssl_certificates c SET npm_proxy_host_id = n.id, npm_domain = COALESCE(n.domain_names[1], '')
FROM npm_proxy_hosts n WHERE n.ssl_certificate_id = c.id;

-- One that was switched off from its own form keeps the other domains off too.
UPDATE npm_proxy_hosts n SET uptime_monitoring_enabled = p.enabled
FROM uptime_probes p WHERE p.npm_proxy_host_id = n.id AND n.uptime_monitoring_enabled <> p.enabled;
UPDATE npm_proxy_hosts n SET ssl_monitoring_enabled = c.enabled
FROM ssl_certificates c WHERE c.npm_proxy_host_id = n.id AND n.ssl_monitoring_enabled <> c.enabled;
UPDATE npm_proxy_hosts SET monitoring_enabled = uptime_monitoring_enabled OR ssl_monitoring_enabled
WHERE monitoring_enabled <> (uptime_monitoring_enabled OR ssl_monitoring_enabled);

CREATE UNIQUE INDEX idx_uptime_probes_npm_domain ON uptime_probes (npm_proxy_host_id, npm_domain) WHERE npm_proxy_host_id IS NOT NULL;
CREATE UNIQUE INDEX idx_ssl_certificates_npm_domain ON ssl_certificates (npm_proxy_host_id, npm_domain) WHERE npm_proxy_host_id IS NOT NULL;
