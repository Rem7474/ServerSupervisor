package models

import "time"

// ========== Uptime / Synthetic Monitoring ==========

// UptimeProbe configures a periodic HTTP, TCP or ICMP check executed from the server.
type UptimeProbe struct {
	ID                  string     `json:"id"`
	Name                string     `json:"name"`
	Type                string     `json:"type"`   // "http" | "tcp" | "icmp"
	Target              string     `json:"target"` // URL for http, host:port for tcp, hostname/IP for icmp
	IntervalSec         int        `json:"interval_sec"`
	TimeoutSec          int        `json:"timeout_sec"`
	ExpectedStatus      int        `json:"expected_status"` // http only
	ExpectedBodyRegex   string     `json:"expected_body_regex"`
	FollowRedirects     bool       `json:"follow_redirects"`
	VerifyTLS           bool       `json:"verify_tls"`
	Enabled             bool       `json:"enabled"`
	LastStatus          string     `json:"last_status"` // up | down | unknown
	LastLatencyMs       *int       `json:"last_latency_ms,omitempty"`
	LastStatusCode      *int       `json:"last_status_code,omitempty"`
	LastError           string     `json:"last_error,omitempty"`
	LastCheckedAt       *time.Time `json:"last_checked_at,omitempty"`
	ConsecutiveFailures int        `json:"consecutive_failures"`
	CreatedAt           time.Time  `json:"created_at"`
	UpdatedAt           time.Time  `json:"updated_at"`
	// SLOTarget is the availability objective in percent (99.9 = "three
	// nines") the SLA view measures this probe against.
	SLOTarget float64 `json:"slo_target"`
	// NPMProxyHostID is set when the probe watches a domain (NPMDomain) of an
	// NPM proxy host — see npm.Service.UpdateProxyHostMonitoring. That host's
	// toggle stays on when the probe is deleted, so callers should warn first.
	NPMProxyHostID     *string `json:"npm_proxy_host_id,omitempty"`
	NPMProxyHostDomain string  `json:"npm_proxy_host_domain,omitempty"`
	// NPMDomain is the domain watched here, one of NPMProxyHostDomains.
	NPMDomain string `json:"npm_domain,omitempty"`
	// NPMProxyHostDomains is every domain of that proxy host, NPMProxyHostDomain first.
	NPMProxyHostDomains []string `json:"npm_proxy_host_domains,omitempty"`
}

// UptimeProbeRequest is the create/update body for an uptime probe. The pointer
// fields default to true server-side when omitted (see uptimeProbeFromRequest).
type UptimeProbeRequest struct {
	Name              string `json:"name" binding:"required"`
	Type              string `json:"type" binding:"required,oneof=http tcp icmp"`
	Target            string `json:"target" binding:"required"`
	IntervalSec       int    `json:"interval_sec"`
	TimeoutSec        int    `json:"timeout_sec"`
	ExpectedStatus    int    `json:"expected_status"`
	ExpectedBodyRegex string `json:"expected_body_regex"`
	FollowRedirects   *bool  `json:"follow_redirects"`
	VerifyTLS         *bool  `json:"verify_tls"`
	Enabled           *bool  `json:"enabled"`
	// SLOTarget is the availability objective in percent. Omitted on create
	// means DefaultSLOTarget; omitted on update keeps the stored value.
	SLOTarget *float64 `json:"slo_target"`
}

// DefaultSLOTarget is the availability objective given to a probe created
// without an explicit one.
const DefaultSLOTarget = 99.9

// UptimeProbeResult is one historical execution sample for an UptimeProbe.
type UptimeProbeResult struct {
	ID         int64     `json:"id"`
	ProbeID    string    `json:"probe_id"`
	CheckedAt  time.Time `json:"checked_at"`
	Success    bool      `json:"success"`
	StatusCode *int      `json:"status_code,omitempty"`
	LatencyMs  int       `json:"latency_ms"`
	Error      string    `json:"error,omitempty"`
}

// UptimeStats aggregates the success/failure split of a probe over a window.
type UptimeStats struct {
	WindowHours      int     `json:"window_hours"`
	TotalChecks      int     `json:"total_checks"`
	SuccessfulChecks int     `json:"successful_checks"`
	UptimePercent    float64 `json:"uptime_percent"`
	AvgLatencyMs     float64 `json:"avg_latency_ms"`
	P95LatencyMs     int     `json:"p95_latency_ms"`
}

// UptimeHistoryBucket is one fixed-width time slice of a probe's results over a
// selected window, used to render the availability bar and latency chart at a
// resolution proportional to the selected window (1h/24h/7j/30j) instead of a
// fixed "last N checks" that only ever reflects the most recent few minutes.
type UptimeHistoryBucket struct {
	BucketStart  time.Time `json:"bucket_start"`
	TotalChecks  int       `json:"total_checks"`
	UpChecks     int       `json:"up_checks"`
	DownChecks   int       `json:"down_checks"`
	AvgLatencyMs float64   `json:"avg_latency_ms"`
}

// ========== SSL/TLS Certificate Monitoring ==========

// SSLCertificate represents a monitored TLS endpoint and its last check result.
type SSLCertificate struct {
	ID            string     `json:"id"`
	Name          string     `json:"name"`
	Host          string     `json:"host"`
	Port          int        `json:"port"`
	ServerName    string     `json:"server_name,omitempty"` // SNI override; empty = use Host
	Enabled       bool       `json:"enabled"`
	LastCheckedAt *time.Time `json:"last_checked_at,omitempty"`
	ValidFrom     *time.Time `json:"valid_from,omitempty"`
	ValidTo       *time.Time `json:"valid_to,omitempty"`
	Issuer        string     `json:"issuer,omitempty"`
	Subject       string     `json:"subject,omitempty"`
	SerialNumber  string     `json:"serial_number,omitempty"`
	DNSNames      []string   `json:"dns_names,omitempty"`
	DaysRemaining *int       `json:"days_remaining,omitempty"`
	LastError     string     `json:"last_error,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
	// See the identical UptimeProbe fields' comment.
	NPMProxyHostID     *string `json:"npm_proxy_host_id,omitempty"`
	NPMProxyHostDomain string  `json:"npm_proxy_host_domain,omitempty"`
	// NPMDomain is the domain watched here, one of NPMProxyHostDomains.
	NPMDomain string `json:"npm_domain,omitempty"`
	// NPMProxyHostDomains is every domain of that proxy host, NPMProxyHostDomain first.
	NPMProxyHostDomains []string `json:"npm_proxy_host_domains,omitempty"`
}

// SSLCertificateRequest is the create/update body for a monitored TLS endpoint.
// Port defaults to 443 and Enabled to true when omitted (see sslCertFromRequest).
type SSLCertificateRequest struct {
	Name       string `json:"name" binding:"required"`
	Host       string `json:"host" binding:"required"`
	Port       int    `json:"port"`
	ServerName string `json:"server_name"`
	Enabled    *bool  `json:"enabled"`
}

// SSLCertificateEvent records one observed certificate version for a monitored
// endpoint. A new row is written whenever the serial_number changes, giving a
// full renewal timeline. detected_at is the first time this serial was seen.
type SSLCertificateEvent struct {
	ID            int64      `json:"id"`
	CertificateID string     `json:"certificate_id"`
	SerialNumber  string     `json:"serial_number"`
	ValidFrom     *time.Time `json:"valid_from,omitempty"`
	ValidTo       *time.Time `json:"valid_to,omitempty"`
	Issuer        string     `json:"issuer,omitempty"`
	Subject       string     `json:"subject,omitempty"`
	DetectedAt    time.Time  `json:"detected_at"`
}
