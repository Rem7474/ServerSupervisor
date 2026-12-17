package database

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/serversupervisor/server/internal/models"
	"golang.org/x/crypto/bcrypt"
)

// ========== Hosts ==========

func marshalTags(tags []string) string {
	if tags == nil {
		return "[]"
	}
	data, err := json.Marshal(tags)
	if err != nil {
		return "[]"
	}
	return string(data)
}

func parseTags(raw string) []string {
	if raw == "" {
		return []string{}
	}
	var tags []string
	if err := json.Unmarshal([]byte(raw), &tags); err != nil {
		return []string{}
	}
	return tags
}

func parseCollectors(raw string) map[string]bool {
	if raw == "" {
		return map[string]bool{}
	}
	var collectors map[string]bool
	if err := json.Unmarshal([]byte(raw), &collectors); err != nil {
		return map[string]bool{}
	}
	return collectors
}

func parseDiagnostics(raw string) []models.DiagnosticIssue {
	if raw == "" {
		return []models.DiagnosticIssue{}
	}
	var issues []models.DiagnosticIssue
	if err := json.Unmarshal([]byte(raw), &issues); err != nil {
		return []models.DiagnosticIssue{}
	}
	if issues == nil {
		issues = []models.DiagnosticIssue{}
	}
	return issues
}

func (db *DB) RegisterHost(ctx context.Context, host *models.Host) error {
	lastSeen := host.LastSeen
	if lastSeen.IsZero() {
		lastSeen = time.Now()
	}
	tagsJSON := marshalTags(host.Tags)
	_, err := db.conn.ExecContext(ctx,
		`INSERT INTO hosts (id, name, hostname, ip_address, os, api_key, tags, status, last_seen)
		 VALUES ($1, $2, $3, $4, $5, $6, CAST($7 AS JSONB), $8, $9)`,
		host.ID, host.Name, host.Hostname, host.IPAddress, host.OS, host.APIKey, tagsJSON, host.Status, lastSeen,
	)
	return err
}

func (db *DB) GetHost(ctx context.Context, id string) (*models.Host, error) {
	var h models.Host
	var tagsJSON, collectorsJSON, diagnosticsJSON string
	err := db.conn.QueryRowContext(ctx,
		`SELECT id, name, hostname, ip_address, os, agent_version, api_key, tags, status, last_seen, created_at, updated_at, collectors::text, diagnostics::text
		 FROM hosts WHERE id = $1`, id,
	).Scan(&h.ID, &h.Name, &h.Hostname, &h.IPAddress, &h.OS, &h.AgentVersion, &h.APIKey, &tagsJSON, &h.Status, &h.LastSeen, &h.CreatedAt, &h.UpdatedAt, &collectorsJSON, &diagnosticsJSON)
	if err != nil {
		return nil, err
	}
	h.Tags = parseTags(tagsJSON)
	h.Collectors = parseCollectors(collectorsJSON)
	h.Diagnostics = parseDiagnostics(diagnosticsJSON)
	return &h, nil
}

func (db *DB) GetHostByAPIKey(ctx context.Context, apiKey string) (*models.Host, error) {
	// API keys use the format "{hostID}.{secret}". Split on the first dot so
	// we can look the host up by primary key and then verify the bcrypt hash.
	idx := strings.IndexByte(apiKey, '.')
	if idx <= 0 || idx == len(apiKey)-1 {
		return nil, fmt.Errorf("invalid API key format")
	}
	hostID, secret := apiKey[:idx], apiKey[idx+1:]

	host, err := db.GetHost(ctx, hostID)
	if err != nil {
		// Perform a dummy bcrypt comparison to normalise response time and
		// prevent an attacker from distinguishing "host not found" from
		// "wrong secret" via timing differences.
		// The hash below is a valid bcrypt hash of an arbitrary placeholder value,
		// not a real credential — nothing is ever hashed to produce it, and no
		// secret it could "leak" exists. NOSONAR: false positive on go:S6437 /
		// secrets:S8215, which can't distinguish this from a committed real secret.
		const dummyHash = "$2a$10$tz.0gDET5/Bc3.ScGwT4DOemFDsphktsjzR7Bkcxy7pWpZD5ls4My" // NOSONAR
		_ = bcrypt.CompareHashAndPassword([]byte(dummyHash), []byte(secret))
		return nil, fmt.Errorf("invalid API key")
	}

	if err := bcrypt.CompareHashAndPassword([]byte(host.APIKey), []byte(secret)); err != nil {
		return nil, fmt.Errorf("invalid API key")
	}
	return host, nil
}

func (db *DB) GetAllHosts(ctx context.Context) ([]models.Host, error) {
	rows, err := db.conn.QueryContext(ctx,
		`SELECT id, name, hostname, ip_address, os, agent_version, tags, status, last_seen, created_at, updated_at, collectors::text, diagnostics::text
		 FROM hosts ORDER BY name`,
	)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var hosts []models.Host
	for rows.Next() {
		var h models.Host
		var tagsJSON, collectorsJSON, diagnosticsJSON string
		if err := rows.Scan(&h.ID, &h.Name, &h.Hostname, &h.IPAddress, &h.OS, &h.AgentVersion, &tagsJSON, &h.Status, &h.LastSeen, &h.CreatedAt, &h.UpdatedAt, &collectorsJSON, &diagnosticsJSON); err != nil {
			return nil, err
		}
		h.Tags = parseTags(tagsJSON)
		h.Collectors = parseCollectors(collectorsJSON)
		h.Diagnostics = parseDiagnostics(diagnosticsJSON)
		hosts = append(hosts, h)
	}
	return hosts, nil
}

// UpdateHostCustomTasks stores the list of available custom tasks for a host.
// tasksJSON must be a valid JSON array (e.g. `[{"id":"x","name":"y"}]`).
func (db *DB) UpdateHostCustomTasks(ctx context.Context, hostID, tasksJSON string) error {
	_, err := db.conn.ExecContext(ctx,
		`UPDATE hosts SET custom_tasks = $1::jsonb WHERE id = $2`,
		tasksJSON, hostID)
	return err
}

// GetHostCustomTasks returns the cached custom task list for a host as a JSON string.
func (db *DB) GetHostCustomTasks(ctx context.Context, hostID string) (string, error) {
	var tasks string
	err := db.conn.QueryRowContext(ctx,
		`SELECT COALESCE(custom_tasks::text, '[]') FROM hosts WHERE id = $1`, hostID).Scan(&tasks)
	return tasks, err
}

// UpdateHostTasksConfigYAML stores the raw tasks.yaml content for a host.
func (db *DB) UpdateHostTasksConfigYAML(ctx context.Context, hostID, yaml string) error {
	_, err := db.conn.ExecContext(ctx,
		`UPDATE hosts SET tasks_config_yaml = $1 WHERE id = $2`,
		yaml, hostID)
	return err
}

// GetHostTasksConfigYAML returns the cached tasks.yaml content for a host.
func (db *DB) GetHostTasksConfigYAML(ctx context.Context, hostID string) (string, error) {
	var yaml string
	err := db.conn.QueryRowContext(ctx,
		`SELECT tasks_config_yaml FROM hosts WHERE id = $1`, hostID).Scan(&yaml)
	return yaml, err
}

// UpdateHostResticProfiles stores the list of resticprofile.yaml profile
// names reported by the agent for a host. profilesJSON must be a valid JSON
// array of strings (e.g. `["files","db"]`).
func (db *DB) UpdateHostResticProfiles(ctx context.Context, hostID, profilesJSON string) error {
	_, err := db.conn.ExecContext(ctx,
		`UPDATE hosts SET restic_profiles = $1::jsonb WHERE id = $2`,
		profilesJSON, hostID)
	return err
}

// GetHostResticProfiles returns the cached restic profile list for a host as
// a JSON array string.
func (db *DB) GetHostResticProfiles(ctx context.Context, hostID string) (string, error) {
	var profiles string
	err := db.conn.QueryRowContext(ctx,
		`SELECT restic_profiles::text FROM hosts WHERE id = $1`, hostID).Scan(&profiles)
	return profiles, err
}

// UpdateHostResticGroups stores the list of resticprofile.yaml "groups"
// section group names reported by the agent for a host. groupsJSON must be a
// valid JSON array of strings (e.g. `["full-backup"]`).
func (db *DB) UpdateHostResticGroups(ctx context.Context, hostID, groupsJSON string) error {
	_, err := db.conn.ExecContext(ctx,
		`UPDATE hosts SET restic_groups = $1::jsonb WHERE id = $2`,
		groupsJSON, hostID)
	return err
}

// GetHostResticGroups returns the cached restic group list for a host as a
// JSON array string.
func (db *DB) GetHostResticGroups(ctx context.Context, hostID string) (string, error) {
	var groups string
	err := db.conn.QueryRowContext(ctx,
		`SELECT restic_groups::text FROM hosts WHERE id = $1`, hostID).Scan(&groups)
	return groups, err
}

func (db *DB) UpdateHostStatus(ctx context.Context, id, status string) error {
	_, err := db.conn.ExecContext(ctx,
		`UPDATE hosts SET status = $1, last_seen = NOW(), updated_at = NOW() WHERE id = $2`,
		status, id,
	)
	return err
}

// GetHostStatus returns the current status of a host ("online", "offline", or "" if not found).
func (db *DB) GetHostStatus(ctx context.Context, id string) string {
	var status string
	_ = db.conn.QueryRowContext(ctx, `SELECT status FROM hosts WHERE id = $1`, id).Scan(&status)
	return status
}

func (db *DB) UpdateHost(ctx context.Context, id string, update *models.HostUpdate) error {
	var tagsJSON *string
	if update.Tags != nil {
		value := marshalTags(*update.Tags)
		tagsJSON = &value
	}
	_, err := db.conn.ExecContext(ctx,
		`UPDATE hosts SET
			name = COALESCE($1, name),
			hostname = COALESCE($2, hostname),
			ip_address = COALESCE($3, ip_address),
			os = COALESCE($4, os),
			agent_version = COALESCE($5, agent_version),
			tags = COALESCE($6::jsonb, tags),
			updated_at = NOW()
		WHERE id = $7`,
		update.Name, update.Hostname, update.IPAddress, update.OS, update.AgentVersion, tagsJSON, id,
	)
	return err
}

func (db *DB) DeleteHost(ctx context.Context, id string) error {
	_, err := db.conn.ExecContext(ctx, `DELETE FROM hosts WHERE id = $1`, id)
	return err
}

func (db *DB) UpdateHostAPIKey(ctx context.Context, id string, apiKeyHash string) error {
	_, err := db.conn.ExecContext(ctx,
		`UPDATE hosts SET api_key = $1, updated_at = NOW() WHERE id = $2`,
		apiKeyHash, id,
	)
	return err
}

// UpdateHostStatusBasedOnLastSeen sets status to 'offline' for hosts not seen
// recently and returns how many rows flipped (so callers can skip work when
// nothing changed).
func (db *DB) UpdateHostStatusBasedOnLastSeen(ctx context.Context, maxOfflineMinutes int) (int64, error) {
	cutoffTime := time.Now().Add(time.Duration(-maxOfflineMinutes) * time.Minute)
	res, err := db.conn.ExecContext(ctx,
		`UPDATE hosts SET status = 'offline' WHERE status != 'offline' AND last_seen < $1`,
		cutoffTime,
	)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return n, nil
}

// MarkHostOfflineIfStale flips a single host to 'offline' if its last_seen is
// older than minStale, and reports whether it actually flipped. Used by the
// agentws disconnect hook to react far faster than
// UpdateHostStatusBasedOnLastSeen's 2-minute sweep when the socket close
// gives us direct evidence — still gated on last_seen so a report that lands
// concurrently with a transient WS drop is not treated as a false offline.
func (db *DB) MarkHostOfflineIfStale(ctx context.Context, hostID string, minStale time.Duration) (bool, error) {
	cutoffTime := time.Now().Add(-minStale)
	res, err := db.conn.ExecContext(ctx,
		`UPDATE hosts SET status = 'offline' WHERE id = $1 AND status != 'offline' AND last_seen < $2`,
		hostID, cutoffTime,
	)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// UpdateHostCollectors updates which collectors/metrics are available on a host.
// collectorsJSON must be a valid JSON object (e.g. `{"docker":true,"smart":false,"cpu_temp":true}`).
func (db *DB) UpdateHostCollectors(ctx context.Context, hostID, collectorsJSON string) error {
	_, err := db.conn.ExecContext(ctx,
		`UPDATE hosts SET collectors = $1::jsonb, updated_at = NOW() WHERE id = $2`,
		collectorsJSON, hostID)
	return err
}

// UpdateHostDiagnostics stores the agent's latest self-check of its own
// config against reality (see models.DiagnosticIssue). diagnosticsJSON must
// be a valid JSON array (possibly empty: `[]`).
func (db *DB) UpdateHostDiagnostics(ctx context.Context, hostID, diagnosticsJSON string) error {
	_, err := db.conn.ExecContext(ctx,
		`UPDATE hosts SET diagnostics = $1::jsonb WHERE id = $2`,
		diagnosticsJSON, hostID)
	return err
}

// GetHostHealthStatus returns status and last_seen for a single host.
func (db *DB) GetHostHealthStatus(ctx context.Context, hostID string) (status string, lastSeen time.Time, err error) {
	err = db.conn.QueryRowContext(ctx,
		`SELECT status, last_seen FROM hosts WHERE id = $1`,
		hostID,
	).Scan(&status, &lastSeen)
	return
}

// CountHosts returns the total number of registered hosts.
func (db *DB) CountHosts(ctx context.Context) (int64, error) {
	var count int64
	err := db.conn.QueryRowContext(ctx, `SELECT COUNT(*) FROM hosts`).Scan(&count)
	return count, err
}
