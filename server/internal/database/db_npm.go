package database

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/lib/pq"
	"github.com/serversupervisor/server/internal/models"
)

// ========== NPM Connections ==========

// NPMConnectionFull includes the secret — only used by the background poller.
// It is never returned to HTTP clients.
type NPMConnectionFull struct {
	models.NPMConnection
	Secret string
}

func (db *DB) CreateNPMConnection(ctx context.Context, req models.NPMConnectionRequest) (*models.NPMConnection, error) {
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	interval := req.PollIntervalSec
	if interval <= 0 {
		interval = 3600
	}
	var id string
	err := db.conn.QueryRowContext(ctx,
		`INSERT INTO npm_connections (name, api_url, identity, secret, host_id, enabled, poll_interval_sec)
		 VALUES ($1,$2,$3,$4,$5,$6,$7) RETURNING id`,
		req.Name, req.APIURL, req.Identity, req.Secret, req.HostID, enabled, interval,
	).Scan(&id)
	if err != nil {
		return nil, err
	}
	return db.GetNPMConnectionByID(ctx, id)
}

func (db *DB) ListNPMConnections(ctx context.Context) ([]models.NPMConnection, error) {
	rows, err := db.conn.QueryContext(ctx,
		`SELECT c.id, c.name, c.api_url, c.identity, c.host_id, c.enabled,
		        c.poll_interval_sec, c.last_error, c.last_error_at, c.last_success_at,
		        c.created_at, c.updated_at,
		        COUNT(p.id) AS proxy_host_count
		 FROM npm_connections c
		 LEFT JOIN npm_proxy_hosts p ON p.connection_id = c.id
		 GROUP BY c.id
		 ORDER BY c.name ASC`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []models.NPMConnection
	for rows.Next() {
		var c models.NPMConnection
		if err := rows.Scan(
			&c.ID, &c.Name, &c.APIURL, &c.Identity, &c.HostID, &c.Enabled,
			&c.PollIntervalSec, &c.LastError, &c.LastErrorAt, &c.LastSuccessAt,
			&c.CreatedAt, &c.UpdatedAt, &c.ProxyHostCount,
		); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (db *DB) GetNPMConnectionByID(ctx context.Context, id string) (*models.NPMConnection, error) {
	var c models.NPMConnection
	err := db.conn.QueryRowContext(ctx,
		`SELECT c.id, c.name, c.api_url, c.identity, c.host_id, c.enabled,
		        c.poll_interval_sec, c.last_error, c.last_error_at, c.last_success_at,
		        c.created_at, c.updated_at,
		        COUNT(p.id) AS proxy_host_count
		 FROM npm_connections c
		 LEFT JOIN npm_proxy_hosts p ON p.connection_id = c.id
		 WHERE c.id = $1
		 GROUP BY c.id`, id,
	).Scan(
		&c.ID, &c.Name, &c.APIURL, &c.Identity, &c.HostID, &c.Enabled,
		&c.PollIntervalSec, &c.LastError, &c.LastErrorAt, &c.LastSuccessAt,
		&c.CreatedAt, &c.UpdatedAt, &c.ProxyHostCount,
	)
	if err != nil {
		return nil, err
	}
	return &c, nil
}

// GetEnabledNPMConnections returns all enabled connections including the secret,
// for use by the background poller only.
func (db *DB) GetEnabledNPMConnections(ctx context.Context) ([]NPMConnectionFull, error) {
	rows, err := db.conn.QueryContext(ctx,
		`SELECT id, name, api_url, identity, secret, host_id, enabled,
		        poll_interval_sec, last_error, last_error_at, last_success_at,
		        created_at, updated_at
		 FROM npm_connections WHERE enabled = true`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []NPMConnectionFull
	for rows.Next() {
		var f NPMConnectionFull
		c := &f.NPMConnection
		if err := rows.Scan(
			&c.ID, &c.Name, &c.APIURL, &c.Identity, &f.Secret, &c.HostID, &c.Enabled,
			&c.PollIntervalSec, &c.LastError, &c.LastErrorAt, &c.LastSuccessAt,
			&c.CreatedAt, &c.UpdatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// GetNPMConnectionSecret retrieves only the secret for a connection. Used by
// the preview and import endpoints that need to authenticate against NPM.
func (db *DB) GetNPMConnectionSecret(ctx context.Context, id string) (string, error) {
	var secret string
	return secret, db.conn.QueryRowContext(ctx, `SELECT secret FROM npm_connections WHERE id = $1`, id).Scan(&secret)
}

func (db *DB) UpdateNPMConnection(ctx context.Context, id string, req models.NPMConnectionRequest) (*models.NPMConnection, error) {
	interval := req.PollIntervalSec
	if interval <= 0 {
		interval = 3600
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	// Preserve existing secret when not provided.
	if req.Secret != "" {
		_, err := db.conn.ExecContext(ctx,
			`UPDATE npm_connections SET name=$2, api_url=$3, identity=$4, secret=$5,
			 host_id=$6, enabled=$7, poll_interval_sec=$8, updated_at=NOW()
			 WHERE id=$1`,
			id, req.Name, req.APIURL, req.Identity, req.Secret, req.HostID, enabled, interval,
		)
		if err != nil {
			return nil, err
		}
	} else {
		_, err := db.conn.ExecContext(ctx,
			`UPDATE npm_connections SET name=$2, api_url=$3, identity=$4,
			 host_id=$5, enabled=$6, poll_interval_sec=$7, updated_at=NOW()
			 WHERE id=$1`,
			id, req.Name, req.APIURL, req.Identity, req.HostID, enabled, interval,
		)
		if err != nil {
			return nil, err
		}
	}
	return db.GetNPMConnectionByID(ctx, id)
}

func (db *DB) DeleteNPMConnection(ctx context.Context, id string) error {
	_, err := db.conn.ExecContext(ctx, `DELETE FROM npm_connections WHERE id = $1`, id)
	return err
}

func (db *DB) UpdateNPMConnectionSuccess(ctx context.Context, id string) error {
	_, err := db.conn.ExecContext(ctx,
		`UPDATE npm_connections SET last_error='', last_error_at=NULL, last_success_at=NOW(), updated_at=NOW() WHERE id=$1`, id)
	return err
}

func (db *DB) UpdateNPMConnectionError(ctx context.Context, id string, errMsg string) error {
	_, err := db.conn.ExecContext(ctx,
		`UPDATE npm_connections SET last_error=$2, last_error_at=NOW(), updated_at=NOW() WHERE id=$1`, id, errMsg)
	return err
}

// ========== NPM Proxy Hosts ==========

func scanNPMProxyHost(rows interface {
	Scan(...any) error
}) (models.NPMProxyHost, error) {
	var h models.NPMProxyHost
	return h, rows.Scan(
		&h.ID, &h.ConnectionID, &h.NPMID,
		pq.Array(&h.DomainNames),
		&h.ForwardHost, &h.ForwardPort, &h.SSLEnabled, &h.NPMEnabled,
		&h.MonitoringEnabled, &h.UptimeMonitoringEnabled, &h.SSLMonitoringEnabled,
		&h.LastSeenAt, &h.CreatedAt, &h.UpdatedAt, &h.ForwardAuth, &h.LocalOnly,
	)
}

const npmProxyHostColumns = `id, connection_id, npm_id, domain_names,
	forward_host, forward_port, ssl_enabled, npm_enabled,
	monitoring_enabled, uptime_monitoring_enabled, ssl_monitoring_enabled,
	last_seen_at, created_at, updated_at, forward_auth, local_only`

func (db *DB) ListNPMProxyHosts(ctx context.Context, connectionID string) ([]models.NPMProxyHost, error) {
	rows, err := db.conn.QueryContext(ctx,
		`SELECT `+npmProxyHostColumns+`
		 FROM npm_proxy_hosts WHERE connection_id = $1
		 ORDER BY domain_names[1] ASC`, connectionID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []models.NPMProxyHost
	for rows.Next() {
		h, err := scanNPMProxyHost(rows)
		if err != nil {
			return nil, err
		}
		if h.DomainNames == nil {
			h.DomainNames = []string{}
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

// UpsertNPMProxyHost inserts or updates a proxy host record (keyed on connection_id + npm_id).
// New rows start with monitoring_enabled=false so the user must explicitly activate monitoring.
// ON CONFLICT never touches monitoring flags — those are owned by UpdateNPMProxyHostSettings.
func (db *DB) UpsertNPMProxyHost(ctx context.Context, h models.NPMProxyHost) (*models.NPMProxyHost, error) {
	domains := h.DomainNames
	if domains == nil {
		domains = []string{}
	}
	var id string
	err := db.conn.QueryRowContext(ctx,
		`INSERT INTO npm_proxy_hosts
		 (connection_id, npm_id, domain_names, forward_host, forward_port, ssl_enabled, npm_enabled,
		  monitoring_enabled, uptime_monitoring_enabled, ssl_monitoring_enabled, last_seen_at, forward_auth, local_only)
		 VALUES ($1,$2,$3,$4,$5,$6,$7, false, false, false, NOW(), $8, $9)
		 ON CONFLICT (connection_id, npm_id) DO UPDATE
		   SET domain_names=EXCLUDED.domain_names, forward_host=EXCLUDED.forward_host,
		       forward_port=EXCLUDED.forward_port, ssl_enabled=EXCLUDED.ssl_enabled,
		       npm_enabled=EXCLUDED.npm_enabled, forward_auth=EXCLUDED.forward_auth,
		       local_only=EXCLUDED.local_only, last_seen_at=NOW(), updated_at=NOW()
		 RETURNING id`,
		h.ConnectionID, h.NPMID, pq.Array(domains), h.ForwardHost, h.ForwardPort, h.SSLEnabled, h.NPMEnabled, h.ForwardAuth, h.LocalOnly,
	).Scan(&id)
	if err != nil {
		return nil, err
	}
	return db.GetNPMProxyHostByID(ctx, id)
}

func (db *DB) GetNPMProxyHostByID(ctx context.Context, id string) (*models.NPMProxyHost, error) {
	row := db.conn.QueryRowContext(ctx,
		`SELECT `+npmProxyHostColumns+` FROM npm_proxy_hosts WHERE id = $1`, id)
	h, err := scanNPMProxyHost(row)
	if err != nil {
		return nil, err
	}
	if h.DomainNames == nil {
		h.DomainNames = []string{}
	}
	return &h, nil
}

// GetNPMProxyHostsByConnectionNPMIDs returns existing proxy-host records keyed by npm_id
// for a connection. Used by the preview endpoint to determine which hosts are already imported.
func (db *DB) GetNPMProxyHostsByConnectionNPMIDs(ctx context.Context, connectionID string) (map[int]models.NPMProxyHost, error) {
	rows, err := db.conn.QueryContext(ctx,
		`SELECT `+npmProxyHostColumns+`
		 FROM npm_proxy_hosts WHERE connection_id = $1`, connectionID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := make(map[int]models.NPMProxyHost)
	for rows.Next() {
		h, err := scanNPMProxyHost(rows)
		if err != nil {
			return nil, err
		}
		if h.DomainNames == nil {
			h.DomainNames = []string{}
		}
		out[h.NPMID] = h
	}
	return out, rows.Err()
}

// RefreshNPMProxyHostSeen updates last_seen_at and npm_enabled for an already-imported host.
func (db *DB) RefreshNPMProxyHostSeen(ctx context.Context, connectionID string, npmID int, npmEnabled bool, lastSeenAt time.Time) error {
	_, err := db.conn.ExecContext(ctx,
		`UPDATE npm_proxy_hosts SET npm_enabled=$3, last_seen_at=$4, updated_at=NOW()
		 WHERE connection_id=$1 AND npm_id=$2`,
		connectionID, npmID, npmEnabled, lastSeenAt,
	)
	return err
}

// UpdateNPMProxyHostNPMEnabled updates the npm_enabled flag after a remote toggle.
func (db *DB) UpdateNPMProxyHostNPMEnabled(ctx context.Context, id string, enabled bool) error {
	_, err := db.conn.ExecContext(ctx,
		`UPDATE npm_proxy_hosts SET npm_enabled=$2, updated_at=NOW() WHERE id=$1`, id, enabled)
	return err
}

// UpdateNPMProxyHostSettings persists the three monitoring toggle columns.
func (db *DB) UpdateNPMProxyHostSettings(ctx context.Context, id string, monitoring, uptime, ssl bool) error {
	_, err := db.conn.ExecContext(ctx,
		`UPDATE npm_proxy_hosts
		 SET monitoring_enabled=$2, uptime_monitoring_enabled=$3, ssl_monitoring_enabled=$4, updated_at=NOW()
		 WHERE id=$1`,
		id, monitoring, uptime, ssl,
	)
	return err
}

// syncNPMMonitoringFlag aligns a toggle of the proxy host linked to a probe or a
// certificate, and those of its other domains, with the one switched on or off
// from its own form. table and the columns are constants of this file.
func (db *DB) syncNPMMonitoringFlag(ctx context.Context, table, flag, otherFlag, id string, enabled bool) error {
	tx, err := db.conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx,
		`UPDATE npm_proxy_hosts n
		 SET `+flag+`=$2, monitoring_enabled=$2 OR n.`+otherFlag+`, updated_at=NOW()
		 FROM `+table+` x
		 WHERE x.id=$1 AND n.id=x.npm_proxy_host_id AND n.`+flag+` IS DISTINCT FROM $2`,
		id, enabled); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE `+table+` SET enabled=$2, updated_at=NOW()
		 WHERE enabled IS DISTINCT FROM $2
		   AND npm_proxy_host_id = (SELECT npm_proxy_host_id FROM `+table+` WHERE id=$1)`,
		id, enabled); err != nil {
		return err
	}
	return tx.Commit()
}

// SyncNPMProxyHostUptimeFlag — see syncNPMMonitoringFlag.
func (db *DB) SyncNPMProxyHostUptimeFlag(ctx context.Context, probeID string, enabled bool) error {
	return db.syncNPMMonitoringFlag(ctx, "uptime_probes", "uptime_monitoring_enabled", "ssl_monitoring_enabled", probeID, enabled)
}

// SyncNPMProxyHostSSLFlag — see syncNPMMonitoringFlag.
func (db *DB) SyncNPMProxyHostSSLFlag(ctx context.Context, certID string, enabled bool) error {
	return db.syncNPMMonitoringFlag(ctx, "ssl_certificates", "ssl_monitoring_enabled", "uptime_monitoring_enabled", certID, enabled)
}

// ListNPMHostProbes returns the probes of a proxy host, one per watched domain.
func (db *DB) ListNPMHostProbes(ctx context.Context, hostID string) ([]models.UptimeProbe, error) {
	return db.queryUptimeProbes(ctx, `WHERE p.npm_proxy_host_id = $1 ORDER BY p.created_at, p.id`, hostID)
}

// ListNPMHostCertificates returns the certificates of a proxy host, one per watched domain.
func (db *DB) ListNPMHostCertificates(ctx context.Context, hostID string) ([]models.SSLCertificate, error) {
	return db.querySSLCertificates(ctx, `WHERE c.npm_proxy_host_id = $1 ORDER BY c.created_at, c.id`, hostID)
}

// LinkUptimeProbe makes a probe the one of a domain of a proxy host.
func (db *DB) LinkUptimeProbe(ctx context.Context, probeID, hostID, domain string) error {
	_, err := db.conn.ExecContext(ctx,
		`UPDATE uptime_probes SET npm_proxy_host_id=$2, npm_domain=$3, updated_at=NOW() WHERE id=$1`, probeID, hostID, domain)
	return err
}

// LinkSSLCertificate makes a certificate the one of a domain of a proxy host.
func (db *DB) LinkSSLCertificate(ctx context.Context, certID, hostID, domain string) error {
	_, err := db.conn.ExecContext(ctx,
		`UPDATE ssl_certificates SET npm_proxy_host_id=$2, npm_domain=$3, updated_at=NOW() WHERE id=$1`, certID, hostID, domain)
	return err
}

// ReleaseUptimeProbe switches off a probe whose domain left its proxy host and
// unlinks it: its history stays, as a probe of its own.
func (db *DB) ReleaseUptimeProbe(ctx context.Context, probeID string) error {
	_, err := db.conn.ExecContext(ctx,
		`UPDATE uptime_probes SET enabled=false, npm_proxy_host_id=NULL, npm_domain='', updated_at=NOW() WHERE id=$1`, probeID)
	return err
}

// ReleaseSSLCertificate is ReleaseUptimeProbe for a certificate.
func (db *DB) ReleaseSSLCertificate(ctx context.Context, certID string) error {
	_, err := db.conn.ExecContext(ctx,
		`UPDATE ssl_certificates SET enabled=false, npm_proxy_host_id=NULL, npm_domain='', updated_at=NOW() WHERE id=$1`, certID)
	return err
}

// FindFreeUptimeProbe returns the id of a probe linked to no proxy host that
// already watches this address, or "".
func (db *DB) FindFreeUptimeProbe(ctx context.Context, target string) (string, error) {
	return db.findFreeID(ctx,
		`SELECT id FROM uptime_probes
		 WHERE npm_proxy_host_id IS NULL AND type='http' AND rtrim(target, '/')=$1
		 ORDER BY enabled DESC, created_at LIMIT 1`, target)
}

// FindFreeSSLCertificate is FindFreeUptimeProbe for the certificate of a domain.
func (db *DB) FindFreeSSLCertificate(ctx context.Context, host string) (string, error) {
	return db.findFreeID(ctx,
		`SELECT id FROM ssl_certificates
		 WHERE npm_proxy_host_id IS NULL AND host=$1 AND port=443 AND server_name IN ('', $1)
		 ORDER BY enabled DESC, created_at LIMIT 1`, host)
}

func (db *DB) findFreeID(ctx context.Context, query, arg string) (string, error) {
	var id string
	err := db.conn.QueryRowContext(ctx, query, arg).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return id, err
}

// SetNPMHostProbesEnabled switches every probe of a proxy host on or off.
func (db *DB) SetNPMHostProbesEnabled(ctx context.Context, hostID string, enabled bool) error {
	_, err := db.conn.ExecContext(ctx,
		`UPDATE uptime_probes SET enabled=$2, updated_at=NOW() WHERE npm_proxy_host_id=$1`, hostID, enabled)
	return err
}

// SetNPMHostCertificatesEnabled switches every certificate of a proxy host on or off.
func (db *DB) SetNPMHostCertificatesEnabled(ctx context.Context, hostID string, enabled bool) error {
	_, err := db.conn.ExecContext(ctx,
		`UPDATE ssl_certificates SET enabled=$2, updated_at=NOW() WHERE npm_proxy_host_id=$1`, hostID, enabled)
	return err
}

// ListAllNPMProxyHostsEnriched returns every imported proxy host with its
// connection name and what is watched of each of its domains.
func (db *DB) ListAllNPMProxyHostsEnriched(ctx context.Context) ([]models.NPMProxyHostEnriched, error) {
	probes, err := db.queryUptimeProbes(ctx, `WHERE p.npm_proxy_host_id IS NOT NULL`)
	if err != nil {
		return nil, err
	}
	certs, err := db.querySSLCertificates(ctx, `WHERE c.npm_proxy_host_id IS NOT NULL`)
	if err != nil {
		return nil, err
	}
	type key struct{ host, domain string }
	probeOf := make(map[key]models.UptimeProbe, len(probes))
	for _, p := range probes {
		probeOf[key{*p.NPMProxyHostID, p.NPMDomain}] = p
	}
	certOf := make(map[key]models.SSLCertificate, len(certs))
	for _, c := range certs {
		certOf[key{*c.NPMProxyHostID, c.NPMDomain}] = c
	}

	rows, err := db.conn.QueryContext(ctx, `
		SELECT p.id, p.connection_id, p.npm_id, p.domain_names,
		       p.forward_host, p.forward_port, p.ssl_enabled, p.npm_enabled,
		       p.monitoring_enabled, p.uptime_monitoring_enabled, p.ssl_monitoring_enabled,
		       p.last_seen_at, p.created_at, p.updated_at, p.forward_auth, p.local_only,
		       c.name AS connection_name
		FROM npm_proxy_hosts p
		JOIN npm_connections c ON c.id = p.connection_id
		ORDER BY c.name ASC, p.domain_names[1] ASC`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []models.NPMProxyHostEnriched
	for rows.Next() {
		var e models.NPMProxyHostEnriched
		h := &e.NPMProxyHost
		if err := rows.Scan(
			&h.ID, &h.ConnectionID, &h.NPMID,
			pq.Array(&h.DomainNames),
			&h.ForwardHost, &h.ForwardPort, &h.SSLEnabled, &h.NPMEnabled,
			&h.MonitoringEnabled, &h.UptimeMonitoringEnabled, &h.SSLMonitoringEnabled,
			&h.LastSeenAt, &h.CreatedAt, &h.UpdatedAt, &h.ForwardAuth, &h.LocalOnly,
			&e.ConnectionName,
		); err != nil {
			return nil, err
		}
		if h.DomainNames == nil {
			h.DomainNames = []string{}
		}
		monitors := make([]models.NPMDomainMonitor, 0, len(h.DomainNames))
		for _, domain := range h.DomainNames {
			m := models.NPMDomainMonitor{Domain: domain}
			if p, ok := probeOf[key{h.ID, domain}]; ok {
				m.UptimeProbeID, m.UptimeStatus, m.UptimeLastLatencyMs = &p.ID, p.LastStatus, p.LastLatencyMs
			}
			if c, ok := certOf[key{h.ID, domain}]; ok {
				m.SSLCertificateID, m.SSLDaysRemaining, m.SSLError = &c.ID, c.DaysRemaining, c.LastError
			}
			monitors = append(monitors, m)
		}
		e.SetMonitors(monitors)
		out = append(out, e)
	}
	return out, rows.Err()
}
