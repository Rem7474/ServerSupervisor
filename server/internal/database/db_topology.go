package database

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/serversupervisor/server/internal/models"
)

// ========== Network Topology ==========

func (db *DB) GetNetworkTopologyConfig(ctx context.Context) (*models.NetworkTopologyConfig, error) {
	var cfg models.NetworkTopologyConfig
	var excludedPortsJSON []byte
	err := db.conn.QueryRowContext(ctx,
		`SELECT id, root_label, root_ip, excluded_ports, service_map, host_overrides, manual_services,
		        COALESCE(authelia_label, ''), COALESCE(authelia_ip, ''),
		        COALESCE(internet_label, ''), COALESCE(internet_ip, ''),
		        COALESCE(node_positions::text, '{}'),
		        COALESCE(root_host_id, ''), COALESCE(authelia_host_id, ''),
		        COALESCE(root_port_id, ''), COALESCE(authelia_port_id, ''),
		        proxy_public, updated_at
		 FROM network_topology_config LIMIT 1`,
	).Scan(&cfg.ID, &cfg.RootLabel, &cfg.RootIP, &excludedPortsJSON, &cfg.ServiceMap,
		&cfg.HostOverrides, &cfg.ManualServices,
		&cfg.AutheliaLabel, &cfg.AutheliaIP, &cfg.InternetLabel, &cfg.InternetIP,
		&cfg.NodePositions,
		&cfg.RootHostID, &cfg.AutheliaHostID,
		&cfg.RootPortID, &cfg.AutheliaPortID,
		&cfg.ProxyPublic, &cfg.UpdatedAt)
	if err != nil {
		if err == sql.ErrNoRows {
			return &models.NetworkTopologyConfig{
				ExcludedPorts:  []int{},
				ServiceMap:     "{}",
				HostOverrides:  "[]",
				ManualServices: "[]",
				NodePositions:  "{}",
				RootPortID:     "",
				AutheliaPortID: "",
				ProxyPublic:    true,
			}, nil
		}
		return nil, err
	}
	if len(excludedPortsJSON) > 0 {
		_ = json.Unmarshal(excludedPortsJSON, &cfg.ExcludedPorts)
	}
	return &cfg, nil
}

// SaveNetworkTopologyConfig writes the whole map and sets cfg.UpdatedAt to its new
// date. When cfg.UpdatedAt is set, it is the version the change was made on: the
// save returns sql.ErrNoRows, and writes nothing, if the stored one is another.
func (db *DB) SaveNetworkTopologyConfig(ctx context.Context, cfg *models.NetworkTopologyConfig) error {
	excludedPortsJSON, _ := json.Marshal(cfg.ExcludedPorts)
	nodePositions := cfg.NodePositions
	if nodePositions == "" {
		nodePositions = "{}"
	}
	var basedOn *time.Time
	if !cfg.UpdatedAt.IsZero() {
		basedOn = &cfg.UpdatedAt
	}
	return db.conn.QueryRowContext(ctx,
		`INSERT INTO network_topology_config (id, root_label, root_ip, excluded_ports, service_map, host_overrides, manual_services,
		        authelia_label, authelia_ip, internet_label, internet_ip, node_positions,
		        root_host_id, authelia_host_id, root_port_id, authelia_port_id, proxy_public, updated_at)
		 VALUES (1, $1, $2, $3::jsonb, $4, $5, $6, $7, $8, $9, $10, $11::jsonb, $12, $13, $14, $15, $17, NOW())
		 ON CONFLICT(id) DO UPDATE SET
		   root_label       = EXCLUDED.root_label,
		   root_ip          = EXCLUDED.root_ip,
		   excluded_ports   = EXCLUDED.excluded_ports,
		   service_map      = EXCLUDED.service_map,
		   host_overrides   = EXCLUDED.host_overrides,
		   manual_services  = EXCLUDED.manual_services,
		   authelia_label   = EXCLUDED.authelia_label,
		   authelia_ip      = EXCLUDED.authelia_ip,
		   internet_label   = EXCLUDED.internet_label,
		   internet_ip      = EXCLUDED.internet_ip,
		   node_positions   = EXCLUDED.node_positions,
		   root_host_id     = EXCLUDED.root_host_id,
		   authelia_host_id = EXCLUDED.authelia_host_id,
		   root_port_id     = EXCLUDED.root_port_id,
		   authelia_port_id = EXCLUDED.authelia_port_id,
		   proxy_public     = EXCLUDED.proxy_public,
		   updated_at       = NOW()
		 WHERE $16::timestamptz IS NULL OR network_topology_config.updated_at = $16::timestamptz
		 RETURNING updated_at`,
		cfg.RootLabel, cfg.RootIP, excludedPortsJSON,
		cfg.ServiceMap, cfg.HostOverrides, cfg.ManualServices,
		cfg.AutheliaLabel, cfg.AutheliaIP, cfg.InternetLabel, cfg.InternetIP,
		nodePositions,
		cfg.RootHostID, cfg.AutheliaHostID,
		cfg.RootPortID, cfg.AutheliaPortID, basedOn, cfg.ProxyPublic,
	).Scan(&cfg.UpdatedAt)
}
