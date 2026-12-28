-- An entry point of the network map has no name until an administrator gives it one:
-- the page shows its role. The labels written by default are dropped where the
-- entry point was never set.
ALTER TABLE network_topology_config
    ALTER COLUMN root_label SET DEFAULT '',
    ALTER COLUMN authelia_label SET DEFAULT '',
    ALTER COLUMN internet_label SET DEFAULT '';

UPDATE network_topology_config SET root_label = '' WHERE root_label = 'Infrastructure' AND root_host_id = '' AND root_ip = '';
UPDATE network_topology_config SET authelia_label = '' WHERE authelia_label = 'Authelia' AND authelia_host_id = '' AND authelia_ip = '';
UPDATE network_topology_config SET internet_label = '' WHERE internet_label = 'Internet';
