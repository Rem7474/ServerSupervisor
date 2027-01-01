package models

import "time"

// ========== Nginx Proxy Manager Integration ==========

// NPMConnection holds credentials and state for one Nginx Proxy Manager instance.
// secret is never serialised to JSON to avoid leaks; it is retrieved only by the
// poller and the test-connection endpoint.
type NPMConnection struct {
	ID              string     `json:"id"`
	Name            string     `json:"name"`
	APIURL          string     `json:"api_url"`
	Identity        string     `json:"identity"`
	HostID          *string    `json:"host_id,omitempty"`
	Enabled         bool       `json:"enabled"`
	PollIntervalSec int        `json:"poll_interval_sec"`
	LastError       string     `json:"last_error,omitempty"`
	LastErrorAt     *time.Time `json:"last_error_at,omitempty"`
	LastSuccessAt   *time.Time `json:"last_success_at,omitempty"`
	ProxyHostCount  int        `json:"proxy_host_count"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

// NPMConnectionRequest is the create/update payload. Secret is optional on update
// (empty value = keep existing). HostID is optional (nullable).
type NPMConnectionRequest struct {
	Name            string  `json:"name" binding:"required"`
	APIURL          string  `json:"api_url" binding:"required"`
	Identity        string  `json:"identity" binding:"required"`
	Secret          string  `json:"secret"`
	HostID          *string `json:"host_id"`
	Enabled         *bool   `json:"enabled"`
	PollIntervalSec int     `json:"poll_interval_sec"`
}

// NPMProxyHost is one proxy-host entry imported from NPM.
// Its probes and certificates, one of each per domain, hold the link to it.
// monitoring_enabled is the master switch; the sub-flags only take effect when it is true.
type NPMProxyHost struct {
	ID                      string    `json:"id"`
	ConnectionID            string    `json:"connection_id"`
	NPMID                   int       `json:"npm_id"`
	DomainNames             []string  `json:"domain_names"`
	ForwardHost             string    `json:"forward_host"`
	ForwardPort             int       `json:"forward_port"`
	SSLEnabled              bool      `json:"ssl_enabled"`
	NPMEnabled              bool      `json:"npm_enabled"`
	ForwardAuth             bool      `json:"forward_auth"` // its Nginx configuration asks an external service to authenticate
	LocalOnly               bool      `json:"local_only"`   // its access list only lets local addresses in
	MonitoringEnabled       bool      `json:"monitoring_enabled"`
	UptimeMonitoringEnabled bool      `json:"uptime_monitoring_enabled"`
	SSLMonitoringEnabled    bool      `json:"ssl_monitoring_enabled"`
	LastSeenAt              time.Time `json:"last_seen_at"`
	CreatedAt               time.Time `json:"created_at"`
	UpdatedAt               time.Time `json:"updated_at"`
}

// NPMDomainMonitor is what is watched of one domain of a proxy host. An id is
// absent while nothing was ever created for the domain.
type NPMDomainMonitor struct {
	Domain              string  `json:"domain"`
	UptimeProbeID       *string `json:"uptime_probe_id,omitempty"`
	UptimeStatus        string  `json:"uptime_status,omitempty"`
	UptimeLastLatencyMs *int    `json:"uptime_last_latency_ms,omitempty"`
	SSLCertificateID    *string `json:"ssl_certificate_id,omitempty"`
	SSLDaysRemaining    *int    `json:"ssl_days_remaining,omitempty"`
	SSLError            string  `json:"ssl_error,omitempty"`
}

// NPMProxyHostEnriched is NPMProxyHost enriched with connection name and what
// is watched of it. The uptime and SSL fields are those of the domain in the
// worst state; Monitors holds every domain, in the order of NPM.
type NPMProxyHostEnriched struct {
	NPMProxyHost
	ConnectionName      string             `json:"connection_name"`
	UptimeProbeID       *string            `json:"uptime_probe_id,omitempty"`
	UptimeStatus        string             `json:"uptime_status,omitempty"`
	UptimeLastLatencyMs *int               `json:"uptime_last_latency_ms,omitempty"`
	SSLCertificateID    *string            `json:"ssl_certificate_id,omitempty"`
	SSLDaysRemaining    *int               `json:"ssl_days_remaining,omitempty"`
	Monitors            []NPMDomainMonitor `json:"monitors"`
}

// SetMonitors records what is watched of each domain and raises the worst of it
// on the host: a probe that is down, then the certificate that ends first.
func (e *NPMProxyHostEnriched) SetMonitors(monitors []NPMDomainMonitor) {
	e.Monitors = monitors
	for _, m := range monitors {
		if m.UptimeProbeID != nil && (e.UptimeProbeID == nil || (m.UptimeStatus == "down" && e.UptimeStatus != "down")) {
			e.UptimeProbeID, e.UptimeStatus, e.UptimeLastLatencyMs = m.UptimeProbeID, m.UptimeStatus, m.UptimeLastLatencyMs
		}
		if m.SSLCertificateID != nil && (e.SSLCertificateID == nil ||
			(m.SSLDaysRemaining != nil && (e.SSLDaysRemaining == nil || *m.SSLDaysRemaining < *e.SSLDaysRemaining))) {
			e.SSLCertificateID, e.SSLDaysRemaining = m.SSLCertificateID, m.SSLDaysRemaining
		}
	}
}

// NPMProxyHostUpdateRequest is the PATCH body for toggling monitoring flags.
// All fields are optional; only the provided ones are applied.
type NPMProxyHostUpdateRequest struct {
	MonitoringEnabled       *bool `json:"monitoring_enabled"`
	UptimeMonitoringEnabled *bool `json:"uptime_monitoring_enabled"`
	SSLMonitoringEnabled    *bool `json:"ssl_monitoring_enabled"`
}

// NPMProxyHostPreview combines live NPM proxy-host data with its import status
// in ServerSupervisor. Returned by the preview endpoint; nothing is written to DB.
type NPMProxyHostPreview struct {
	NPMID            int      `json:"npm_id"`
	DomainNames      []string `json:"domain_names"`
	ForwardHost      string   `json:"forward_host"`
	ForwardPort      int      `json:"forward_port"`
	SSLEnabled       bool     `json:"ssl_enabled"`
	NPMEnabled       bool     `json:"npm_enabled"`
	AlreadyImported  bool     `json:"already_imported"`
	UptimeProbeID    *string  `json:"uptime_probe_id,omitempty"`
	SSLCertificateID *string  `json:"ssl_certificate_id,omitempty"`
}
