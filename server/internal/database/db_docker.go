package database

import (
	"context"
	"encoding/json"

	"github.com/lib/pq"
	"github.com/serversupervisor/server/internal/models"
)

// ========== Docker Containers ==========

// boundDigests keeps what an agent sends within a sane size; the column is not
// nullable.
func boundDigests(digests []string) []string {
	out := []string{}
	for _, d := range digests {
		if d != "" && len(d) <= 128 && len(out) < 8 {
			out = append(out, d)
		}
	}
	return out
}

func (db *DB) UpsertDockerContainers(ctx context.Context, hostID string, containers []models.DockerContainer) error {
	ids := make([]string, 0, len(containers))
	for _, c := range containers {
		labelsJSON, _ := json.Marshal(c.Labels)
		envVarsJSON, _ := json.Marshal(c.EnvVars)
		volumesJSON, _ := json.Marshal(c.Volumes)
		networksJSON, _ := json.Marshal(c.Networks)
		_, err := db.conn.ExecContext(ctx, `
			INSERT INTO docker_containers (id, host_id, container_id, name, image, image_tag, image_id, image_digest, image_digests, state, status, created, ports, labels, env_vars, volumes, networks, net_rx_bytes, net_tx_bytes, updated_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,NOW())
			ON CONFLICT (id) DO UPDATE SET
				name         = EXCLUDED.name,
				image        = EXCLUDED.image,
				image_tag    = EXCLUDED.image_tag,
				image_id     = EXCLUDED.image_id,
				image_digest = EXCLUDED.image_digest,
				image_digests = EXCLUDED.image_digests,
				state        = EXCLUDED.state,
				status       = EXCLUDED.status,
				created      = EXCLUDED.created,
				ports        = EXCLUDED.ports,
				labels       = EXCLUDED.labels,
				env_vars     = EXCLUDED.env_vars,
				volumes      = EXCLUDED.volumes,
				networks     = EXCLUDED.networks,
				net_rx_bytes = EXCLUDED.net_rx_bytes,
				net_tx_bytes = EXCLUDED.net_tx_bytes,
				updated_at   = NOW()`,
			c.ID, hostID, c.ContainerID, c.Name, c.Image, c.ImageTag, c.ImageID, c.ImageDigest, pq.Array(boundDigests(c.ImageDigests)), c.State, c.Status, c.Created, c.Ports,
			string(labelsJSON), string(envVarsJSON), string(volumesJSON), string(networksJSON),
			c.NetRxBytes, c.NetTxBytes,
		)
		if err != nil {
			return err
		}
		ids = append(ids, c.ID)
	}

	if len(ids) > 0 {
		_, err := db.conn.ExecContext(ctx, 
			`DELETE FROM docker_containers WHERE host_id = $1 AND NOT (id = ANY($2))`,
			hostID, pq.Array(ids),
		)
		return err
	}
	_, err := db.conn.ExecContext(ctx, `DELETE FROM docker_containers WHERE host_id = $1`, hostID)
	return err
}

func (db *DB) GetDockerContainers(ctx context.Context, hostID string) ([]models.DockerContainer, error) {
	rows, err := db.conn.QueryContext(ctx, 
		`SELECT id, host_id, container_id, name, image, image_tag, image_id, image_digest, image_digests, state, status, created, ports, labels,
		 COALESCE(env_vars::text, '{}'), COALESCE(volumes::text, '[]'), COALESCE(networks::text, '[]'),
		 COALESCE(net_rx_bytes, 0), COALESCE(net_tx_bytes, 0), updated_at
		 FROM docker_containers WHERE host_id = $1 ORDER BY name`, hostID,
	)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var containers []models.DockerContainer
	for rows.Next() {
		var c models.DockerContainer
		var labelsJSON, envVarsJSON, volumesJSON, networksJSON string
		if err := rows.Scan(&c.ID, &c.HostID, &c.ContainerID, &c.Name, &c.Image, &c.ImageTag, &c.ImageID, &c.ImageDigest, pq.Array(&c.ImageDigests),
			&c.State, &c.Status, &c.Created, &c.Ports, &labelsJSON, &envVarsJSON, &volumesJSON, &networksJSON,
			&c.NetRxBytes, &c.NetTxBytes, &c.UpdatedAt); err != nil {
			continue
		}
		_ = json.Unmarshal([]byte(labelsJSON), &c.Labels)
		_ = json.Unmarshal([]byte(envVarsJSON), &c.EnvVars)
		_ = json.Unmarshal([]byte(volumesJSON), &c.Volumes)
		_ = json.Unmarshal([]byte(networksJSON), &c.Networks)
		containers = append(containers, c)
	}
	return containers, nil
}

func (db *DB) GetAllDockerContainers(ctx context.Context) ([]models.DockerContainer, error) {
	rows, err := db.conn.QueryContext(ctx, 
		`SELECT dc.id, dc.host_id, h.name, dc.container_id, dc.name, dc.image, dc.image_tag, dc.image_id, dc.image_digest, dc.image_digests,
		 dc.state, dc.status, dc.created, dc.ports, dc.labels,
		 COALESCE(dc.env_vars::text, '{}'), COALESCE(dc.volumes::text, '[]'), COALESCE(dc.networks::text, '[]'),
		 COALESCE(dc.net_rx_bytes, 0), COALESCE(dc.net_tx_bytes, 0), dc.updated_at
		 FROM docker_containers dc
		 JOIN hosts h ON dc.host_id = h.id
		 ORDER BY h.name, dc.name`,
	)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var containers []models.DockerContainer
	for rows.Next() {
		var c models.DockerContainer
		var labelsJSON, envVarsJSON, volumesJSON, networksJSON string
		if err := rows.Scan(&c.ID, &c.HostID, &c.Hostname, &c.ContainerID, &c.Name, &c.Image, &c.ImageTag, &c.ImageID, &c.ImageDigest, pq.Array(&c.ImageDigests),
			&c.State, &c.Status, &c.Created, &c.Ports, &labelsJSON, &envVarsJSON, &volumesJSON, &networksJSON,
			&c.NetRxBytes, &c.NetTxBytes, &c.UpdatedAt); err != nil {
			continue
		}
		_ = json.Unmarshal([]byte(labelsJSON), &c.Labels)
		_ = json.Unmarshal([]byte(envVarsJSON), &c.EnvVars)
		_ = json.Unmarshal([]byte(volumesJSON), &c.Volumes)
		_ = json.Unmarshal([]byte(networksJSON), &c.Networks)
		containers = append(containers, c)
	}
	return containers, nil
}

// ========== Docker Networks ==========

func (db *DB) UpsertDockerNetworks(ctx context.Context, hostID string, networks []models.DockerNetwork) error {
	if _, err := db.conn.ExecContext(ctx, `DELETE FROM docker_networks WHERE host_id = $1`, hostID); err != nil {
		return err
	}
	for _, n := range networks {
		containerIDsJSON, _ := json.Marshal(n.ContainerIDs)
		_, err := db.conn.ExecContext(ctx, 
			`INSERT INTO docker_networks (id, host_id, network_id, name, driver, scope, container_ids, updated_at)
 VALUES ($1, $2, $3, $4, $5, $6, $7, NOW())`,
			n.ID, hostID, n.NetworkID, n.Name, n.Driver, n.Scope, containerIDsJSON,
		)
		if err != nil {
			return err
		}
	}
	return nil
}

func (db *DB) GetDockerNetworksByHost(ctx context.Context, hostID string) ([]models.DockerNetwork, error) {
	rows, err := db.conn.QueryContext(ctx, 
		`SELECT id, host_id, network_id, name, driver, scope, container_ids, updated_at
		 FROM docker_networks WHERE host_id = $1`,
		hostID,
	)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var networks []models.DockerNetwork
	for rows.Next() {
		var n models.DockerNetwork
		var containerIDsJSON []byte
		if err := rows.Scan(&n.ID, &n.HostID, &n.NetworkID, &n.Name, &n.Driver, &n.Scope, &containerIDsJSON, &n.UpdatedAt); err != nil {
			continue
		}
		_ = json.Unmarshal(containerIDsJSON, &n.ContainerIDs)
		networks = append(networks, n)
	}
	return networks, nil
}

// GetDockerContainerByID returns a single container by its DB UUID.
func (db *DB) GetDockerContainerByID(ctx context.Context, id string) (*models.DockerContainer, error) {
	var c models.DockerContainer
	var labelsJSON, envVarsJSON, volumesJSON, networksJSON string
	err := db.conn.QueryRowContext(ctx,
		`SELECT id, host_id, container_id, name, image, image_tag, image_id, image_digest, image_digests, state, status, created, ports, labels,
		 COALESCE(env_vars::text, '{}'), COALESCE(volumes::text, '[]'), COALESCE(networks::text, '[]'),
		 COALESCE(net_rx_bytes, 0), COALESCE(net_tx_bytes, 0), updated_at
		 FROM docker_containers WHERE id = $1`, id,
	).Scan(&c.ID, &c.HostID, &c.ContainerID, &c.Name, &c.Image, &c.ImageTag, &c.ImageID, &c.ImageDigest, pq.Array(&c.ImageDigests),
		&c.State, &c.Status, &c.Created, &c.Ports, &labelsJSON, &envVarsJSON, &volumesJSON, &networksJSON,
		&c.NetRxBytes, &c.NetTxBytes, &c.UpdatedAt)
	if err != nil {
		return nil, err
	}
	_ = json.Unmarshal([]byte(labelsJSON), &c.Labels)
	_ = json.Unmarshal([]byte(envVarsJSON), &c.EnvVars)
	_ = json.Unmarshal([]byte(volumesJSON), &c.Volumes)
	_ = json.Unmarshal([]byte(networksJSON), &c.Networks)
	return &c, nil
}

// ListDockerContainersForAlerts returns id, name, image, state for all containers on a host.
// Lighter than GetDockerContainers — no JSONB deserialization needed for alert evaluation.
func (db *DB) ListDockerContainersForAlerts(ctx context.Context, hostID string) ([]models.DockerContainer, error) {
	rows, err := db.conn.QueryContext(ctx,
		`SELECT id, host_id, container_id, name, image, image_tag, state FROM docker_containers WHERE host_id = $1 ORDER BY name`, hostID,
	)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var containers []models.DockerContainer
	for rows.Next() {
		var c models.DockerContainer
		if err := rows.Scan(&c.ID, &c.HostID, &c.ContainerID, &c.Name, &c.Image, &c.ImageTag, &c.State); err != nil {
			continue
		}
		containers = append(containers, c)
	}
	return containers, nil
}

// CountRunningDockerContainersByHost returns the number of running containers on a host.
func (db *DB) CountRunningDockerContainersByHost(ctx context.Context, hostID string) (int, error) {
	var count int
	err := db.conn.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM docker_containers WHERE host_id = $1 AND state = 'running'`, hostID,
	).Scan(&count)
	return count, err
}

// ListDockerContainersByComposeProject returns containers belonging to a Compose project on a host.
// Matches on the com.docker.compose.project label stored in the JSONB labels column.
func (db *DB) ListDockerContainersByComposeProject(ctx context.Context, hostID, projectName string) ([]models.DockerContainer, error) {
	rows, err := db.conn.QueryContext(ctx,
		`SELECT id, host_id, container_id, name, image, image_tag, state
		 FROM docker_containers
		 WHERE host_id = $1
		   AND labels->>'com.docker.compose.project' = $2
		 ORDER BY name`,
		hostID, projectName,
	)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var containers []models.DockerContainer
	for rows.Next() {
		var c models.DockerContainer
		if err := rows.Scan(&c.ID, &c.HostID, &c.ContainerID, &c.Name, &c.Image, &c.ImageTag, &c.State); err != nil {
			continue
		}
		containers = append(containers, c)
	}
	return containers, nil
}

// GetDockerComposeServiceCounts returns the number of declared services in the compose project
// and how many distinct services have at least one running container on the host.
// The "degraded" count is declared - running.
func (db *DB) GetDockerComposeServiceCounts(ctx context.Context, hostID, projectName string) (declared, running int, err error) {
	var servicesJSON string
	err = db.conn.QueryRowContext(ctx,
		`SELECT COALESCE(services::text, '[]') FROM compose_projects WHERE host_id = $1 AND name = $2`,
		hostID, projectName,
	).Scan(&servicesJSON)
	if err != nil {
		return 0, 0, err
	}

	var services []string
	_ = json.Unmarshal([]byte(servicesJSON), &services)
	declared = len(services)
	if declared == 0 {
		return 0, 0, nil
	}

	err = db.conn.QueryRowContext(ctx,
		`SELECT COUNT(DISTINCT labels->>'com.docker.compose.service')
		 FROM docker_containers
		 WHERE host_id = $1
		   AND labels->>'com.docker.compose.project' = $2
		   AND state = 'running'`,
		hostID, projectName,
	).Scan(&running)
	return declared, running, err
}

func (db *DB) GetAllDockerNetworks(ctx context.Context) ([]models.DockerNetwork, error) {
	rows, err := db.conn.QueryContext(ctx, 
		`SELECT id, host_id, network_id, name, driver, scope, container_ids, updated_at
		 FROM docker_networks ORDER BY host_id, name`,
	)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var networks []models.DockerNetwork
	for rows.Next() {
		var n models.DockerNetwork
		var containerIDsJSON []byte
		if err := rows.Scan(&n.ID, &n.HostID, &n.NetworkID, &n.Name, &n.Driver, &n.Scope, &containerIDsJSON, &n.UpdatedAt); err != nil {
			continue
		}
		_ = json.Unmarshal(containerIDsJSON, &n.ContainerIDs)
		networks = append(networks, n)
	}
	return networks, nil
}

