package config

import (
	"fmt"
	"math"
	"reflect"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

type bounds struct{ min, max int }

func (b bounds) contains(n int) bool { return n >= b.min && n <= b.max }

func (b bounds) String() string {
	if b.max == math.MaxInt {
		return fmt.Sprintf("au moins %d", b.min)
	}
	return fmt.Sprintf("de %d à %d", b.min, b.max)
}

var (
	positive = bounds{1, math.MaxInt}
	// Under 5 s the agent spends its time collecting; 0 or less, and a value
	// that overflows a duration, stop the process.
	reportIntervalBounds = bounds{5, 86400}
	priorityBounds       = bounds{0, 7}
)

// removedKeys are keys agent.yaml files in the field may still hold.
var removedKeys = map[string]string{
	"apt_auto_update_on_start": "la clé apt_auto_update_on_start n'existe plus et peut être supprimée : avec collect_apt, l'agent lance apt-get update à chaque démarrage",
}

// Keys returns the agent.yaml keys, in the order of the Config fields.
func Keys() []string {
	t := reflect.TypeOf(Config{})
	keys := []string{}
	for i := range t.NumField() {
		if tag, _, _ := strings.Cut(t.Field(i).Tag.Get("yaml"), ","); tag != "" && tag != "-" {
			keys = append(keys, tag)
		}
	}
	return keys
}

// warnUnknownKeys reports the keys of the file that set nothing.
func (c *Config) warnUnknownKeys(data []byte) {
	var raw map[string]yaml.Node
	if err := yaml.Unmarshal(data, &raw); err != nil {
		return // Load has already parsed the file
	}
	known := Keys()
	unknown := []string{}
	for key := range raw {
		if !slices.Contains(known, key) {
			unknown = append(unknown, key)
		}
	}
	slices.Sort(unknown)
	for _, key := range unknown {
		if msg, ok := removedKeys[key]; ok {
			c.Warnings = append(c.Warnings, msg)
			continue
		}
		// A line pasted by mistake can end up as a key: keep only its start.
		if r := []rune(key); len(r) > 40 {
			key = string(r[:12]) + "…"
		}
		c.warnf("clé inconnue dans agent.yaml : %q — elle est ignorée (faute de frappe ?)", key)
	}
}

// validate replaces what cannot be used by the default, with a warning.
func (c *Config) validate() {
	def := defaultConfig()
	for _, f := range []struct {
		key   string
		value *int
		def   int
		b     bounds
	}{
		{"report_interval", &c.ReportInterval, def.ReportInterval, reportIntervalBounds},
		{"max_report_body_bytes", &c.MaxReportBodyBytes, def.MaxReportBodyBytes, positive},
		{"web_logs_tail_lines", &c.WebLogsTailLines, def.WebLogsTailLines, positive},
		{"web_logs_top_n", &c.WebLogsTopN, def.WebLogsTopN, positive},
		{"web_logs_requests_limit", &c.WebLogsRequestsLimit, def.WebLogsRequestsLimit, positive},
		{"network_flows_top_n", &c.NetworkFlowsTopN, def.NetworkFlowsTopN, positive},
		{"journal_min_priority", &c.JournalMinPriority, def.JournalMinPriority, priorityBounds},
		{"journal_buffer_max_mb", &c.JournalBufferMaxMB, def.JournalBufferMaxMB, positive},
		{"restic_backup_idle_timeout_minutes", &c.ResticBackupIdleTimeoutMinutes, def.ResticBackupIdleTimeoutMinutes, positive},
	} {
		if !f.b.contains(*f.value) {
			c.warnf("%s hors limites (attendu : %s) — valeur par défaut %d utilisée", f.key, f.b, f.def)
			*f.value = f.def
		}
	}
	if !(c.ResticProgressFPS > 0) {
		c.warnf("restic_progress_fps doit être un nombre positif — valeur par défaut %g utilisée", def.ResticProgressFPS)
		c.ResticProgressFPS = def.ResticProgressFPS
	}

	switch strings.ToLower(strings.TrimSpace(c.LogLevel)) {
	case "debug", "info", "warn", "warning", "error":
	case "":
		c.LogLevel = def.LogLevel
	default:
		c.warnf("log_level invalide (attendu : debug, info, warn ou error) — %s utilisé", def.LogLevel)
		c.LogLevel = def.LogLevel
	}
	switch strings.ToLower(strings.TrimSpace(c.LogFormat)) {
	case "text", "json":
	case "":
		c.LogFormat = def.LogFormat
	default:
		c.warnf("log_format invalide (attendu : text ou json) — %s utilisé", def.LogFormat)
		c.LogFormat = def.LogFormat
	}
}

// Values written by --init that the administrator has to replace.
const (
	exampleServerURL = "http://your-server:8080"
	exampleAPIKey    = "your-api-key-here"
)

func (c *Config) warnExampleValues() {
	if c.ServerURL == exampleServerURL {
		c.warnf("server_url est encore l'adresse d'exemple — indiquez celle de votre serveur")
	}
	if c.APIKey == exampleAPIKey {
		c.warnf("api_key est encore la valeur d'exemple — indiquez la clé de cet hôte")
	}
}
