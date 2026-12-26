package config

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

const DefaultJWTSecret = "change-me-in-production-please"

// ErrInsecureConfig is returned by ValidateStrict when the configuration
// contains values unsafe for production (default JWT secret, default admin
// password, default DB password) and APP_ENV is not "dev"/"development".
var ErrInsecureConfig = errors.New("insecure configuration detected")

// DefaultDockerMinMajor is the oldest Docker Engine major maintained upstream.
const DefaultDockerMinMajor = 29

type Config struct {
	// Server
	Port       string
	BaseURL    string
	TLSEnabled bool // Whether HTTPS is enabled
	// DemoMode disables every background job/poller that makes a real
	// outbound network call (Proxmox VE, Nginx Proxy Manager, uptime/SSL
	// probes, Git release tracking) — see main.go's job/poller wiring.
	// Orthogonal to APP_ENV=dev (which only relaxes secret validation):
	// a real local dev setup against a real Proxmox box must not have its
	// pollers silently disabled just because APP_ENV=dev is convenient for
	// the JWT secret auto-generation. Env-only by design — never read back
	// from OverrideFromDB, so it can't be flipped at runtime via the
	// Settings UI (that would defeat the "zero network calls" guarantee the
	// demo/screenshot pipeline relies on).
	DemoMode bool

	// MetricsEnabled turns on GET /metrics (Prometheus). MetricsToken is the
	// bearer token that endpoint requires; without one it stays off. Both are
	// env-only (not stored in the settings table).
	MetricsEnabled bool
	MetricsToken   string

	// Centralised logs (VictoriaLogs). Disabled by default: with LogsEnabled
	// false, POST /api/agent/logs answers 503 and the read API is hidden.
	// LogsMaxBatchBytes bounds one agent upload (decompressed); LogsHostRate is
	// the sustained lines/second one host may send.
	LogsEnabled       bool
	VictoriaLogsURL   string
	LogsMaxBatchBytes int
	LogsHostRate      int

	// MCP server and its OAuth authorization server. Disabled by default: /mcp,
	// /oauth/* and their metadata then answer 404. OAuthTokenKey keys the hashes
	// of the codes and tokens; OAuthTokenKeyPrevious stays accepted while the key
	// is being replaced. MCPClientIDs lists the only accepted clients. Env-only.
	MCPEnabled            bool
	MCPClientIDs          []string
	OAuthTokenKey         string
	OAuthTokenKeyPrevious string

	// Logging
	LogLevel  string // debug|info|warn|error
	LogFormat string // json|text

	// Proxies
	TrustedProxyCIDRs []string
	AllowedOrigins    []string // Extra allowed WebSocket origins (ALLOWED_ORIGINS env var)

	// Database
	DBHost     string
	DBPort     string
	DBUser     string
	DBPassword string
	DBName     string
	DBSSLMode  string

	// Auth
	JWTSecret              string
	JWTExpiration          time.Duration
	RefreshTokenExpiration time.Duration
	APIKeyHeader           string
	AdminUser              string
	AdminPassword          string

	// OIDC / SSO
	OIDCEnabled            bool
	OIDCDisplayName        string
	OIDCIssuerURL          string
	OIDCClientID           string
	OIDCClientSecret       string
	OIDCRedirectURL        string
	OIDCScopes             []string
	OIDCUsernameClaim      string
	OIDCEmailClaim         string
	OIDCGroupsClaim        string
	OIDCAdminGroup         string
	OIDCOperatorGroup      string
	OIDCViewerGroup        string
	OIDCDefaultRole        string
	OIDCAutoCreateUser     bool
	OIDCAllowLocalLogin    bool
	OIDCInsecureSkipVerify bool

	// Rate limiting
	RateLimitRPS        int
	RateLimitBurst      int
	AgentRateLimitRPS   int
	AgentRateLimitBurst int

	// GitHub
	GitHubToken        string
	GitHubPollInterval time.Duration

	// DockerImagePollInterval is the cadence of the ambient Docker image-version
	// engine (internal/services/dockerversions), which refreshes one registry
	// digest per distinct image:tag running across the whole fleet. Deliberately
	// much slower than GitHubPollInterval: this scans every image, not just the
	// handful with a release tracker, and anonymous Docker Hub pulls are rate
	// limited per source IP.
	DockerImagePollInterval time.Duration

	// Alerts
	NotifyURL     string
	NtfyAuthToken string
	// Incoming-webhook URLs of the Slack/Teams/Discord channels. The URL is
	// the credential, so all three are secrets.
	SlackWebhookURL   string
	TeamsWebhookURL   string
	DiscordWebhookURL string
	SMTPHost          string
	SMTPPort          int
	SMTPUser          string
	SMTPPass          string
	SMTPFrom          string
	SMTPTo            string
	SMTPTLS           bool

	// Metrics and Audit retention
	MetricsRetentionDays int
	AuditRetentionDays   int
	WebLogsRetentionDays int
	// NetworkFlowsRetentionDays governs network_flow_metrics ("top talkers"),
	// which stores remote IPs — a potentially identifying value, hence a
	// short applicative-job retention (internal/background/network_flows.go)
	// rather than a fixed TimescaleDB policy, same posture as WebLogsRetentionDays.
	NetworkFlowsRetentionDays int
	// ExposureDockerMinMajor is the oldest Docker Engine major version still
	// considered maintained (finding docker_engine_eol); 0 disables it.
	ExposureDockerMinMajor int
	// DiscoveryAllowedSubnets restricts the agent-run port scans and SNMP
	// probes to these declared IPv4 CIDRs (on top of the always-enforced
	// RFC 1918 rule). Empty means any private range.
	DiscoveryAllowedSubnets []string
	// DiscoveryPortScanMaxPorts caps the port list of one scan (1-4096).
	DiscoveryPortScanMaxPorts int
	// AuditRetentionDaysByCategory overrides AuditRetentionDays per audit
	// log category (models.AuditCategories' keys) — settings-only (no env
	// var: a per-category map doesn't fit the flat KEY=value env shape the
	// rest of this config uses). A category absent from the map falls back
	// to AuditRetentionDays. See internal/background/audit.go.
	AuditRetentionDaysByCategory map[string]int

	// Threat detection (web logs) — admin-tunable coefficients behind the
	// BotView "IPs suspectes" score. See internal/threatdetect.Weights for
	// what each one does; defaults mirror threatdetect.DefaultWeights().
	ThreatWeightWordPress        float64
	ThreatWeightAdminPanel       float64
	ThreatWeightPathTraversal    float64
	ThreatWeightKnownScanner     float64
	ThreatWeightSuspiciousMethod float64
	ThreatWeightStatus2xx        float64
	ThreatWeightStatus3xx        float64
	ThreatWeightStatus404        float64
	ThreatWeightStatus4xxOther   float64
	ThreatWeightStatus5xx        float64
	ThreatWeightBreadth          float64
	ThreatWeightHits             float64
	ThreatThresholdMedium        float64
	ThreatThresholdHigh          float64
	ThreatThresholdCritical      float64
}

// AppEnv reports the current deployment environment ("dev"/"development"
// for local work, anything else — including unset — is treated as production).
func AppEnv() string {
	return strings.ToLower(strings.TrimSpace(getEnv("APP_ENV", "production")))
}

// IsDevEnv returns true when APP_ENV is "dev" or "development".
func IsDevEnv() bool {
	e := AppEnv()
	return e == "dev" || e == "development"
}

// GenerateRandomSecret returns a 64-character hex string (32 random bytes).
// Used as a fallback when JWT_SECRET is unset so runs work out of the box
// without ever using a hardcoded default.
func GenerateRandomSecret() string {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		// Extremely unlikely; fall back to the well-known default
		return DefaultJWTSecret
	}
	return hex.EncodeToString(b[:])
}

// GenerateRandomPassword returns a cryptographically secure random password
// composed of uppercase, lowercase, digits and symbols.
func GenerateRandomPassword(length int) string {
	if length <= 0 {
		return ""
	}
	const charset = "abcdefghijkmnopqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789!@#$%^&*"
	bytes := make([]byte, length)
	if _, err := rand.Read(bytes); err != nil {
		for i := range bytes {
			bytes[i] = charset[(i*7+13)%len(charset)]
		}
		return string(bytes)
	}
	for i, b := range bytes {
		bytes[i] = charset[int(b)%len(charset)]
	}
	return string(bytes)
}

// logFormatDefault honours LOG_FORMAT when set, otherwise defaults to
// human-friendly text in dev and machine-parseable json in production.
func logFormatDefault() string {
	if v := strings.TrimSpace(os.Getenv("LOG_FORMAT")); v != "" {
		return v
	}
	if IsDevEnv() {
		return "text"
	}
	return "json"
}

func Load() *Config {
	jwtSecret := os.Getenv("JWT_SECRET")
	if jwtSecret == "" && IsDevEnv() {
		jwtSecret = GenerateRandomSecret()
	}

	return &Config{
		Port:       getEnv("SERVER_PORT", "8080"),
		BaseURL:    getEnv("BASE_URL", "http://localhost:8080"),
		TLSEnabled: getBoolEnv("TLS_ENABLED", false),
		DemoMode:   getBoolEnv("DEMO_MODE", false),

		MetricsEnabled: getBoolEnv("METRICS_ENABLED", false),
		MetricsToken:   getEnv("METRICS_TOKEN", ""),

		LogsEnabled:       getBoolEnv("LOGS_ENABLED", false),
		VictoriaLogsURL:   getEnv("VICTORIALOGS_URL", "http://victorialogs:9428"),
		LogsMaxBatchBytes: getIntEnv("LOGS_MAX_BATCH_BYTES", 5<<20),
		LogsHostRate:      getIntEnv("LOGS_HOST_RATE", 500),

		MCPEnabled:            getBoolEnv("MCP_ENABLED", false),
		MCPClientIDs:          getCSVEnvOrDefault("MCP_CLIENT_IDS", strings.Split(DefaultMCPClientIDs, ",")),
		OAuthTokenKey:         getEnv("OAUTH_TOKEN_KEY", ""),
		OAuthTokenKeyPrevious: getEnv("OAUTH_TOKEN_KEY_PREVIOUS", ""),

		LogLevel:  getEnv("LOG_LEVEL", "info"),
		LogFormat: logFormatDefault(),

		TrustedProxyCIDRs: getCSVEnv("TRUSTED_PROXIES"),
		AllowedOrigins:    getCSVEnv("ALLOWED_ORIGINS"),

		DBHost:     getEnv("DB_HOST", "localhost"),
		DBPort:     getEnv("DB_PORT", "5432"),
		DBUser:     getEnv("DB_USER", "supervisor"),
		DBPassword: getEnv("DB_PASSWORD", "supervisor"),
		DBName:     getEnv("DB_NAME", "serversupervisor"),
		DBSSLMode:  getEnv("DB_SSLMODE", "disable"),

		JWTSecret:              jwtSecret,
		JWTExpiration:          getDurationEnv("JWT_EXPIRATION", 24*time.Hour),
		RefreshTokenExpiration: getDurationEnv("REFRESH_TOKEN_EXPIRATION", 7*24*time.Hour),
		APIKeyHeader:           "X-API-Key",
		AdminUser:              getEnv("ADMIN_USER", "admin"),
		AdminPassword:          getEnv("ADMIN_PASSWORD", ""),

		// OIDC / SSO
		OIDCEnabled:            getBoolEnv("OIDC_ENABLED", false),
		OIDCDisplayName:        getEnv("OIDC_DISPLAY_NAME", "SSO / OpenID Connect"),
		OIDCIssuerURL:          getEnv("OIDC_ISSUER_URL", ""),
		OIDCClientID:           getEnv("OIDC_CLIENT_ID", ""),
		OIDCClientSecret:       getEnv("OIDC_CLIENT_SECRET", ""),
		OIDCRedirectURL:        getEnv("OIDC_REDIRECT_URL", ""),
		OIDCScopes:             getCSVEnvOrDefault("OIDC_SCOPES", []string{"openid", "profile", "email", "groups"}),
		OIDCUsernameClaim:      getEnv("OIDC_USERNAME_CLAIM", "preferred_username"),
		OIDCEmailClaim:         getEnv("OIDC_EMAIL_CLAIM", "email"),
		OIDCGroupsClaim:        getEnv("OIDC_GROUPS_CLAIM", "groups"),
		OIDCAdminGroup:         getEnv("OIDC_ADMIN_GROUP", "serversupervisor-admins"),
		OIDCOperatorGroup:      getEnv("OIDC_OPERATOR_GROUP", "serversupervisor-operators"),
		OIDCViewerGroup:        getEnv("OIDC_VIEWER_GROUP", "serversupervisor-viewers"),
		OIDCDefaultRole:        getEnv("OIDC_DEFAULT_ROLE", "viewer"),
		OIDCAutoCreateUser:     getBoolEnv("OIDC_AUTO_CREATE_USER", true),
		OIDCAllowLocalLogin:    getBoolEnv("OIDC_ALLOW_LOCAL_LOGIN", true),
		OIDCInsecureSkipVerify: getBoolEnv("OIDC_INSECURE_SKIP_VERIFY", false),

		RateLimitRPS:        getIntEnv("RATE_LIMIT_RPS", 100),
		RateLimitBurst:      getIntEnv("RATE_LIMIT_BURST", 200),
		AgentRateLimitRPS:   getIntEnv("AGENT_RATE_LIMIT_RPS", 20),
		AgentRateLimitBurst: getIntEnv("AGENT_RATE_LIMIT_BURST", 40),

		GitHubToken:        getEnv("GITHUB_TOKEN", ""),
		GitHubPollInterval: getDurationEnv("GITHUB_POLL_INTERVAL", 15*time.Minute),

		DockerImagePollInterval: getDurationEnv("DOCKER_IMAGE_POLL_INTERVAL", 6*time.Hour),

		NotifyURL:         getEnv("NOTIFY_URL", ""),
		NtfyAuthToken:     getEnv("NTFY_AUTH_TOKEN", ""),
		SlackWebhookURL:   getEnv("SLACK_WEBHOOK_URL", ""),
		TeamsWebhookURL:   getEnv("TEAMS_WEBHOOK_URL", ""),
		DiscordWebhookURL: getEnv("DISCORD_WEBHOOK_URL", ""),
		SMTPHost:          getEnv("SMTP_HOST", ""),
		SMTPPort:          getIntEnv("SMTP_PORT", 587),
		SMTPUser:          getEnv("SMTP_USER", ""),
		SMTPPass:          getEnv("SMTP_PASS", ""),
		SMTPFrom:          getEnv("SMTP_FROM", ""),
		SMTPTo:            getEnv("SMTP_TO", ""),
		SMTPTLS:           getBoolEnv("SMTP_TLS", true),

		MetricsRetentionDays:      getIntEnv("METRICS_RETENTION_DAYS", 30),
		AuditRetentionDays:        getIntEnv("AUDIT_RETENTION_DAYS", 90),
		WebLogsRetentionDays:      getIntEnv("WEB_LOGS_RETENTION_DAYS", 30),
		ExposureDockerMinMajor:    getIntEnv("EXPOSURE_DOCKER_MIN_MAJOR", DefaultDockerMinMajor),
		NetworkFlowsRetentionDays: getIntEnv("NETWORK_FLOWS_RETENTION_DAYS", 14),
		DiscoveryAllowedSubnets:   getCSVEnv("DISCOVERY_ALLOWED_SUBNETS"),
		DiscoveryPortScanMaxPorts: getIntEnv("DISCOVERY_PORT_SCAN_MAX_PORTS", 1024),

		// Defaults below must match internal/threatdetect.DefaultWeights() —
		// duplicated as literals rather than imported so this leaf config
		// package doesn't need to depend on the models/threatdetect chain.
		ThreatWeightWordPress:        getFloatEnv("THREAT_WEIGHT_WORDPRESS", 2),
		ThreatWeightAdminPanel:       getFloatEnv("THREAT_WEIGHT_ADMIN_PANEL", 3),
		ThreatWeightPathTraversal:    getFloatEnv("THREAT_WEIGHT_PATH_TRAVERSAL", 5),
		ThreatWeightKnownScanner:     getFloatEnv("THREAT_WEIGHT_KNOWN_SCANNER", 4),
		ThreatWeightSuspiciousMethod: getFloatEnv("THREAT_WEIGHT_SUSPICIOUS_METHOD", 2),
		ThreatWeightStatus2xx:        getFloatEnv("THREAT_WEIGHT_STATUS_2XX", 0.1),
		ThreatWeightStatus3xx:        getFloatEnv("THREAT_WEIGHT_STATUS_3XX", 1),
		ThreatWeightStatus404:        getFloatEnv("THREAT_WEIGHT_STATUS_404", 2),
		ThreatWeightStatus4xxOther:   getFloatEnv("THREAT_WEIGHT_STATUS_4XX", 1.5),
		ThreatWeightStatus5xx:        getFloatEnv("THREAT_WEIGHT_STATUS_5XX", 3),
		ThreatWeightBreadth:          getFloatEnv("THREAT_WEIGHT_BREADTH", 3),
		ThreatWeightHits:             getFloatEnv("THREAT_WEIGHT_HITS", 2),
		ThreatThresholdMedium:        getFloatEnv("THREAT_THRESHOLD_MEDIUM", 15),
		ThreatThresholdHigh:          getFloatEnv("THREAT_THRESHOLD_HIGH", 50),
		ThreatThresholdCritical:      getFloatEnv("THREAT_THRESHOLD_CRITICAL", 150),
	}
}

// DBSettingsLoader is a minimal interface to avoid import cycles.
type DBSettingsLoader interface {
	GetAllSettings(ctx context.Context) (map[string]string, error)
}

// OverrideFromDB applies DB-persisted settings on top of env vars, and
// reports which setting keys it actually applied (i.e. which keys a
// DB-stored value takes precedence over its env var for). Call this after
// the database is connected.
//
// The returned map is the single source of truth for "does the UI/DB value
// actually win over ENV for this key" — internal/services/config (the admin
// configuration UI) uses it to report the real effective source instead of
// assuming ENV always wins, which used to contradict what this function
// does two lines above it (see that package's doc comments for the bug this
// fixed). Deriving it from the same execution that applies the values,
// rather than a second hand-maintained list of keys, means the two can't
// drift apart the way a duplicate list would.
func (c *Config) OverrideFromDB(db DBSettingsLoader) map[string]bool {
	applied := make(map[string]bool)
	settings, err := db.GetAllSettings(context.Background())
	if err != nil {
		return applied
	}
	if v, ok := settings["smtp_host"]; ok && v != "" {
		c.SMTPHost = v
		applied["smtp_host"] = true
	}
	if v, ok := settings["smtp_port"]; ok && v != "" {
		if i, err := strconv.Atoi(v); err == nil {
			c.SMTPPort = i
			applied["smtp_port"] = true
		}
	}
	if v, ok := settings["smtp_user"]; ok && v != "" {
		c.SMTPUser = v
		applied["smtp_user"] = true
	}
	if v, ok := settings["smtp_pass"]; ok && v != "" {
		c.SMTPPass = v
		applied["smtp_pass"] = true
	}
	if v, ok := settings["smtp_from"]; ok && v != "" {
		c.SMTPFrom = v
		applied["smtp_from"] = true
	}
	if v, ok := settings["smtp_to"]; ok && v != "" {
		c.SMTPTo = v
		applied["smtp_to"] = true
	}
	if v, ok := settings["smtp_tls"]; ok {
		c.SMTPTLS = v == "true" || v == "1"
		applied["smtp_tls"] = true
	}
	if v, ok := settings["ntfy_url"]; ok && v != "" {
		c.NotifyURL = v
		applied["ntfy_url"] = true
	}
	if v, ok := settings["ntfy_auth_token"]; ok && v != "" {
		c.NtfyAuthToken = v
		applied["ntfy_auth_token"] = true
	}
	if v, ok := settings["slack_webhook_url"]; ok && v != "" {
		c.SlackWebhookURL = v
		applied["slack_webhook_url"] = true
	}
	if v, ok := settings["teams_webhook_url"]; ok && v != "" {
		c.TeamsWebhookURL = v
		applied["teams_webhook_url"] = true
	}
	if v, ok := settings["discord_webhook_url"]; ok && v != "" {
		c.DiscordWebhookURL = v
		applied["discord_webhook_url"] = true
	}
	if v, ok := settings["github_token"]; ok && v != "" {
		c.GitHubToken = v
		applied["github_token"] = true
	}
	if v, ok := settings["metrics_retention_days"]; ok && v != "" {
		if i, err := strconv.Atoi(v); err == nil {
			c.MetricsRetentionDays = i
			applied["metrics_retention_days"] = true
		}
	}
	if v, ok := settings["audit_retention_days"]; ok && v != "" {
		if i, err := strconv.Atoi(v); err == nil {
			c.AuditRetentionDays = i
			applied["audit_retention_days"] = true
		}
	}
	if v, ok := settings["audit_retention_days_by_category"]; ok && v != "" {
		var byCategory map[string]int
		if err := json.Unmarshal([]byte(v), &byCategory); err == nil {
			c.AuditRetentionDaysByCategory = byCategory
			applied["audit_retention_days_by_category"] = true
		}
	}
	if v, ok := settings["exposure_docker_min_major"]; ok && v != "" {
		if i, err := strconv.Atoi(v); err == nil && i >= 0 {
			c.ExposureDockerMinMajor = i
			applied["exposure_docker_min_major"] = true
		}
	}
	if v, ok := settings["web_logs_retention_days"]; ok && v != "" {
		if i, err := strconv.Atoi(v); err == nil {
			c.WebLogsRetentionDays = i
			applied["web_logs_retention_days"] = true
		}
	}
	if v, ok := settings["network_flows_retention_days"]; ok && v != "" {
		if i, err := strconv.Atoi(v); err == nil {
			c.NetworkFlowsRetentionDays = i
			applied["network_flows_retention_days"] = true
		}
	}
	if v, ok := settings["discovery_allowed_subnets"]; ok && v != "" {
		c.DiscoveryAllowedSubnets = parseCSV(v)
		applied["discovery_allowed_subnets"] = true
	}
	if v, ok := settings["discovery_port_scan_max_ports"]; ok && v != "" {
		if i, err := strconv.Atoi(v); err == nil {
			c.DiscoveryPortScanMaxPorts = i
			applied["discovery_port_scan_max_ports"] = true
		}
	}
	if c.JWTSecret == "" {
		if v, ok := settings["jwt_secret"]; ok && v != "" {
			c.JWTSecret = v
			applied["jwt_secret"] = true
		}
	}
	if v, ok := settings["jwt_expiration"]; ok && v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			c.JWTExpiration = d
			applied["jwt_expiration"] = true
		}
	}
	if v, ok := settings["refresh_token_expiration"]; ok && v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			c.RefreshTokenExpiration = d
			applied["refresh_token_expiration"] = true
		}
	}
	if v, ok := settings["oidc_enabled"]; ok {
		c.OIDCEnabled = v == "true" || v == "1"
		applied["oidc_enabled"] = true
	}
	if v, ok := settings["oidc_display_name"]; ok && v != "" {
		c.OIDCDisplayName = v
		applied["oidc_display_name"] = true
	}
	if v, ok := settings["oidc_issuer_url"]; ok && v != "" {
		c.OIDCIssuerURL = v
		applied["oidc_issuer_url"] = true
	}
	if v, ok := settings["oidc_client_id"]; ok && v != "" {
		c.OIDCClientID = v
		applied["oidc_client_id"] = true
	}
	if v, ok := settings["oidc_client_secret"]; ok && v != "" {
		c.OIDCClientSecret = v
		applied["oidc_client_secret"] = true
	}
	if v, ok := settings["oidc_redirect_url"]; ok && v != "" {
		c.OIDCRedirectURL = v
		applied["oidc_redirect_url"] = true
	}
	if v, ok := settings["oidc_scopes"]; ok && v != "" {
		c.OIDCScopes = parseCSV(v)
		applied["oidc_scopes"] = true
	}
	if v, ok := settings["oidc_username_claim"]; ok && v != "" {
		c.OIDCUsernameClaim = v
		applied["oidc_username_claim"] = true
	}
	if v, ok := settings["oidc_email_claim"]; ok && v != "" {
		c.OIDCEmailClaim = v
		applied["oidc_email_claim"] = true
	}
	if v, ok := settings["oidc_groups_claim"]; ok && v != "" {
		c.OIDCGroupsClaim = v
		applied["oidc_groups_claim"] = true
	}
	if v, ok := settings["oidc_admin_group"]; ok && v != "" {
		c.OIDCAdminGroup = v
		applied["oidc_admin_group"] = true
	}
	if v, ok := settings["oidc_operator_group"]; ok && v != "" {
		c.OIDCOperatorGroup = v
		applied["oidc_operator_group"] = true
	}
	if v, ok := settings["oidc_viewer_group"]; ok && v != "" {
		c.OIDCViewerGroup = v
		applied["oidc_viewer_group"] = true
	}
	if v, ok := settings["oidc_default_role"]; ok && v != "" {
		c.OIDCDefaultRole = v
		applied["oidc_default_role"] = true
	}
	if v, ok := settings["oidc_auto_create_user"]; ok {
		c.OIDCAutoCreateUser = v == "true" || v == "1"
		applied["oidc_auto_create_user"] = true
	}
	if v, ok := settings["oidc_allow_local_login"]; ok {
		c.OIDCAllowLocalLogin = v == "true" || v == "1"
		applied["oidc_allow_local_login"] = true
	}
	if v, ok := settings["oidc_insecure_skip_verify"]; ok {
		c.OIDCInsecureSkipVerify = v == "true" || v == "1"
		applied["oidc_insecure_skip_verify"] = true
	}

	overrideFloat(settings, "threat_weight_wordpress", &c.ThreatWeightWordPress, applied)
	overrideFloat(settings, "threat_weight_adminpanel", &c.ThreatWeightAdminPanel, applied)
	overrideFloat(settings, "threat_weight_pathtraversal", &c.ThreatWeightPathTraversal, applied)
	overrideFloat(settings, "threat_weight_knownscanner", &c.ThreatWeightKnownScanner, applied)
	overrideFloat(settings, "threat_weight_suspiciousmethod", &c.ThreatWeightSuspiciousMethod, applied)
	overrideFloat(settings, "threat_weight_status_2xx", &c.ThreatWeightStatus2xx, applied)
	overrideFloat(settings, "threat_weight_status_3xx", &c.ThreatWeightStatus3xx, applied)
	overrideFloat(settings, "threat_weight_status_404", &c.ThreatWeightStatus404, applied)
	overrideFloat(settings, "threat_weight_status_4xx", &c.ThreatWeightStatus4xxOther, applied)
	overrideFloat(settings, "threat_weight_status_5xx", &c.ThreatWeightStatus5xx, applied)
	overrideFloat(settings, "threat_weight_breadth", &c.ThreatWeightBreadth, applied)
	overrideFloat(settings, "threat_weight_hits", &c.ThreatWeightHits, applied)
	overrideFloat(settings, "threat_threshold_medium", &c.ThreatThresholdMedium, applied)
	overrideFloat(settings, "threat_threshold_high", &c.ThreatThresholdHigh, applied)
	overrideFloat(settings, "threat_threshold_critical", &c.ThreatThresholdCritical, applied)

	return applied
}

// overrideFloat applies settings[key] to *dst when present and parseable,
// leaving the existing value (env var or hardcoded default) untouched
// otherwise. Used for the threat-detection weights, where the zero value
// (0) is a legitimate admin choice — unlike the int fields above, it can't
// double as a "not set" sentinel.
func overrideFloat(settings map[string]string, key string, dst *float64, applied map[string]bool) {
	if v, ok := settings[key]; ok && v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			*dst = f
			applied[key] = true
		}
	}
}

// Validate returns a list of human-readable warnings for insecure or invalid
// configuration values. The server can still start when warnings are present,
// but they should be addressed before deploying to production.
func (c *Config) Validate() []string {
	var warnings []string
	if c.JWTSecret == DefaultJWTSecret {
		warnings = append(warnings, "JWT_SECRET is using the default insecure value — set a unique secret in production")
	}
	if c.AdminPassword == "admin" {
		warnings = append(warnings, "ADMIN_PASSWORD is 'admin' — change it immediately")
	}
	if c.DBPassword == "supervisor" {
		warnings = append(warnings, "DB_PASSWORD is using the default value ('supervisor') — change it in production if postgres is accessible from outside")
	}
	if c.MetricsRetentionDays <= 0 {
		warnings = append(warnings, "METRICS_RETENTION_DAYS must be a positive integer")
	}
	if c.AuditRetentionDays <= 0 {
		warnings = append(warnings, "AUDIT_RETENTION_DAYS must be a positive integer")
	}
	if c.WebLogsRetentionDays <= 0 {
		warnings = append(warnings, "WEB_LOGS_RETENTION_DAYS must be a positive integer")
	}
	if c.NetworkFlowsRetentionDays <= 0 {
		warnings = append(warnings, "NETWORK_FLOWS_RETENTION_DAYS must be a positive integer")
	}
	return warnings
}

// ValidateStrict returns ErrInsecureConfig (wrapped with details) when any
// insecure default is detected and APP_ENV is not a development environment.
// Server startup should refuse to continue in that case.
//
// An empty JWTSecret/AdminPassword deliberately passes: main.go calls this
// before generating and persisting a random JWT secret (when unset) and
// before bootstrapAdminAccount generates a random admin password (when
// unset) — this function only guards against a *known-bad* value being
// explicitly configured, not against "not yet generated". That ordering is
// load-bearing: calling ValidateStrict after either generation step, or
// changing either generator to leave its field empty on success, would
// silently defeat this check for the value it's supposed to guard.
func (c *Config) ValidateStrict() error {
	if IsDevEnv() {
		return nil
	}
	var problems []string
	if c.JWTSecret == DefaultJWTSecret {
		problems = append(problems, "JWT_SECRET must not use the default insecure value")
	} else if c.JWTSecret != "" && len(c.JWTSecret) < 32 {
		problems = append(problems, "JWT_SECRET is too short (minimum 32 characters)")
	}
	if c.AdminPassword == "admin" {
		problems = append(problems, "ADMIN_PASSWORD must not be 'admin'")
	} else if c.AdminPassword != "" && len(c.AdminPassword) < 8 {
		problems = append(problems, "ADMIN_PASSWORD must be at least 8 characters if specified")
	}
	if c.DBPassword == "supervisor" {
		problems = append(problems, "DB_PASSWORD must not be the default 'supervisor' in production")
	}
	if c.OIDCEnabled {
		if c.OIDCIssuerURL == "" {
			problems = append(problems, "OIDC_ISSUER_URL is required when OIDC_ENABLED is true")
		}
		if c.OIDCClientID == "" {
			problems = append(problems, "OIDC_CLIENT_ID is required when OIDC_ENABLED is true")
		}
		if c.OIDCRedirectURL == "" {
			problems = append(problems, "OIDC_REDIRECT_URL is required when OIDC_ENABLED is true")
		}
	}
	if len(problems) == 0 {
		return nil
	}
	return errors.Join(ErrInsecureConfig, errors.New(strings.Join(problems, "; ")))
}

// ValidateDiscovery checks the active-discovery settings read from the
// environment. Unlike ValidateStrict it applies in every environment: an
// invalid DISCOVERY_ALLOWED_SUBNETS entry (space separator, address without
// prefix, public range, text) would otherwise change which ranges can be
// scanned, so startup is refused.
func (c *Config) ValidateDiscovery() error {
	if len(c.DiscoveryAllowedSubnets) > 0 {
		if err := validatePrivateCIDRList(strings.Join(c.DiscoveryAllowedSubnets, ",")); err != nil {
			return fmt.Errorf("DISCOVERY_ALLOWED_SUBNETS: %w", err)
		}
	}
	if c.DiscoveryPortScanMaxPorts != 0 {
		if err := validatePortScanMaxPorts(strconv.Itoa(c.DiscoveryPortScanMaxPorts)); err != nil {
			return fmt.Errorf("DISCOVERY_PORT_SCAN_MAX_PORTS: %w", err)
		}
	}
	return nil
}

// DefaultMCPClientIDs are the metadata documents of Claude (web, desktop,
// mobile and scheduled tasks) and Claude Code.
const DefaultMCPClientIDs = "https://claude.ai/oauth/mcp-oauth-client-metadata,https://claude.ai/oauth/claude-code-client-metadata"

// ValidateMCP refuses to start the MCP server without what protects it: a key
// for the token hashes, and a public address over HTTPS.
func (c *Config) ValidateMCP() error {
	if !c.MCPEnabled {
		return nil
	}
	if len(c.OAuthTokenKey) < 32 {
		return errors.New("OAUTH_TOKEN_KEY must be at least 32 characters when MCP_ENABLED is true")
	}
	if p := c.OAuthTokenKeyPrevious; p != "" && len(p) < 32 {
		return errors.New("OAUTH_TOKEN_KEY_PREVIOUS must be at least 32 characters")
	}
	u, err := url.Parse(c.BaseURL)
	if err != nil || u.Host == "" || strings.Trim(u.Path, "/") != "" || u.RawQuery != "" || u.Fragment != "" {
		return errors.New("BASE_URL must be an origin without a path when MCP_ENABLED is true")
	}
	local := u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1"
	if u.Scheme != "https" && (u.Scheme != "http" || !local) {
		return errors.New("BASE_URL must use https when MCP_ENABLED is true")
	}
	for _, id := range c.MCPClientIDs {
		if v, err := url.Parse(id); err != nil || v.Scheme != "https" || v.Host == "" {
			return fmt.Errorf("MCP_CLIENT_IDS: %q is not an https address", id)
		}
	}
	return nil
}

func (c *Config) DBDSN() string {
	return "host=" + c.DBHost +
		" port=" + c.DBPort +
		" user=" + c.DBUser +
		" password=" + c.DBPassword +
		" dbname=" + c.DBName +
		" sslmode=" + c.DBSSLMode
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func getIntEnv(key string, fallback int) int {
	if v := os.Getenv(key); v != "" {
		if i, err := strconv.Atoi(v); err == nil {
			return i
		}
	}
	return fallback
}

func getFloatEnv(key string, fallback float64) float64 {
	if v := os.Getenv(key); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			return f
		}
	}
	return fallback
}

func getDurationEnv(key string, fallback time.Duration) time.Duration {
	if v := os.Getenv(key); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			return d
		}
	}
	return fallback
}

func getBoolEnv(key string, fallback bool) bool {
	if v := os.Getenv(key); v != "" {
		return v == "true" || v == "1"
	}
	return fallback
}

func parseCSV(v string) []string {
	parts := strings.Split(v, ",")
	var out []string
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func getCSVEnv(key string) []string {
	if v := os.Getenv(key); v != "" {
		return parseCSV(v)
	}
	return nil
}

func getCSVEnvOrDefault(key string, fallback []string) []string {
	if v := os.Getenv(key); v != "" {
		if out := parseCSV(v); len(out) > 0 {
			return out
		}
	}
	return fallback
}
