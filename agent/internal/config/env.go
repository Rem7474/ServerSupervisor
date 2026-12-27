package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

// applyEnv overrides the file with the SUPERVISOR_* variables (for Docker and
// Kubernetes deployments). An empty variable counts as unset; an unreadable one
// keeps the value of the file and leaves a warning.
func (c *Config) applyEnv() {
	envString("SUPERVISOR_SERVER_URL", &c.ServerURL)
	envString("SUPERVISOR_API_KEY", &c.APIKey)
	c.envInt("SUPERVISOR_REPORT_INTERVAL", &c.ReportInterval, reportIntervalBounds)
	c.envInt("SUPERVISOR_MAX_REPORT_BODY_BYTES", &c.MaxReportBodyBytes, positive)
	c.envBool("SUPERVISOR_COLLECT_DOCKER", &c.CollectDocker)
	c.envBool("SUPERVISOR_COLLECT_APT", &c.CollectAPT)
	c.envBool("SUPERVISOR_COLLECT_SMART", &c.CollectSMART)
	c.envBool("SUPERVISOR_COLLECT_CPU_TEMPERATURE", &c.CollectCPUTemperature)

	// The BOT_DETECTION and NPM_ANALYTICS names are older aliases of WEB_LOGS.
	c.envBool("SUPERVISOR_COLLECT_WEB_LOGS", &c.CollectWebLogs)
	c.envBool("SUPERVISOR_COLLECT_BOT_DETECTION", &c.CollectWebLogs)
	c.envBool("SUPERVISOR_COLLECT_NPM_ANALYTICS", &c.CollectWebLogs)
	envList("SUPERVISOR_WEB_LOGS_LOG_PATHS", &c.WebLogsLogPaths)
	envList("SUPERVISOR_BOT_DETECTION_LOG_PATHS", &c.WebLogsLogPaths)
	if len(c.WebLogsLogPaths) == 0 {
		envList("SUPERVISOR_NPM_ANALYTICS_LOG_PATHS", &c.WebLogsLogPaths)
	}
	for _, prefix := range []string{"SUPERVISOR_WEB_LOGS", "SUPERVISOR_BOT_DETECTION", "SUPERVISOR_NPM_ANALYTICS"} {
		c.envInt(prefix+"_TAIL_LINES", &c.WebLogsTailLines, positive)
		c.envInt(prefix+"_TOP_N", &c.WebLogsTopN, positive)
	}
	c.envInt("SUPERVISOR_WEB_LOGS_REQUESTS_LIMIT", &c.WebLogsRequestsLimit, positive)
	envString("SUPERVISOR_WEB_LOGS_CURSOR_FILE", &c.WebLogsCursorFile)

	c.envBool("SUPERVISOR_DISABLE_WS_PUSH", &c.DisableWSPush)
	c.envBool("SUPERVISOR_ALLOW_NETWORK_SCAN", &c.AllowNetworkScan)
	c.envBool("SUPERVISOR_INSECURE_SKIP_VERIFY", &c.InsecureSkipVerify)
	envString("SUPERVISOR_LOG_LEVEL", &c.LogLevel)
	envString("SUPERVISOR_LOG_FORMAT", &c.LogFormat)

	c.envBool("SUPERVISOR_COLLECT_CROWDSEC_CORRELATION", &c.CollectCrowdSecCorrelation)
	envString("SUPERVISOR_CROWDSEC_CONNECTION_STRING", &c.CrowdSecConnectionString)
	envString("SUPERVISOR_CROWDSEC_API_KEY", &c.CrowdSecAPIKey)
	envString("SUPERVISOR_CROWDSEC_ALERTS_MACHINE_ID", &c.CrowdSecAlertsMachineID)
	envString("SUPERVISOR_CROWDSEC_ALERTS_PASSWORD", &c.CrowdSecAlertsPassword)

	c.envBool("SUPERVISOR_COLLECT_NETWORK_FLOWS", &c.CollectNetworkFlows)
	c.envInt("SUPERVISOR_NETWORK_FLOWS_TOP_N", &c.NetworkFlowsTopN, positive)
	c.envBool("SUPERVISOR_NETWORK_FLOWS_L7_CAPTURE", &c.NetworkFlowsL7Capture)
	c.envBool("SUPERVISOR_COLLECT_EXPOSURE", &c.CollectExposure)

	c.envBool("SUPERVISOR_COLLECT_INVENTORY", &c.CollectInventory)
	c.envBool("SUPERVISOR_INVENTORY_ONLY", &c.InventoryOnly)
	envString("SUPERVISOR_INVENTORY_TOKEN", &c.InventoryToken)
	envString("SUPERVISOR_INVENTORY_TOKEN_FILE", &c.InventoryTokenFile)
	c.envBool("SUPERVISOR_INVENTORY_APP_PROBES", &c.InventoryAppProbes)

	c.envBool("SUPERVISOR_COLLECT_JOURNAL_STREAM", &c.CollectJournalStream)
	c.envInt("SUPERVISOR_JOURNAL_MIN_PRIORITY", &c.JournalMinPriority, priorityBounds)
	envList("SUPERVISOR_JOURNAL_UNITS_EXCLUDE", &c.JournalUnitsExclude)
	c.envInt("SUPERVISOR_JOURNAL_BUFFER_MAX_MB", &c.JournalBufferMaxMB, positive)
	c.envBool("SUPERVISOR_COLLECT_DOCKER_LOGS", &c.CollectDockerLogs)
	envList("SUPERVISOR_DOCKER_LOGS_EXCLUDE", &c.DockerLogsExclude)
	envString("SUPERVISOR_LOGS_SPOOL_DIR", &c.LogsSpoolDir)

	c.envBool("SUPERVISOR_COLLECT_RESTIC", &c.CollectRestic)
	envString("SUPERVISOR_RESTIC_BIN", &c.ResticBin)
	envString("SUPERVISOR_RESTIC_CONF_PATH", &c.ResticConfPath)
	envString("SUPERVISOR_RESTIC_RUN_SCRIPT_PATH", &c.ResticRunScriptPath)
	envString("SUPERVISOR_RESTIC_STATUS_FILE_PATH", &c.ResticStatusFilePath)
	envString("SUPERVISOR_RESTIC_PROFILE_CONFIG_PATH", &c.ResticProfileConfigPath)
	c.envBool("SUPERVISOR_RESTIC_ENABLE_PROGRESS", &c.ResticEnableProgress)
	c.envFloat("SUPERVISOR_RESTIC_PROGRESS_FPS", &c.ResticProgressFPS)
	c.envInt("SUPERVISOR_RESTIC_BACKUP_IDLE_TIMEOUT_MINUTES", &c.ResticBackupIdleTimeoutMinutes, positive)
}

func (c *Config) warnf(format string, args ...any) {
	c.Warnings = append(c.Warnings, fmt.Sprintf(format, args...))
}

func envString(name string, dst *string) {
	if v := strings.TrimSpace(os.Getenv(name)); v != "" {
		*dst = v
	}
}

func envList(name string, dst *[]string) {
	parts := []string{}
	for _, p := range strings.Split(os.Getenv(name), ",") {
		if p = strings.TrimSpace(p); p != "" {
			parts = append(parts, p)
		}
	}
	if len(parts) > 0 {
		*dst = parts
	}
}

// ParseBool reads true/1/yes/on and false/0/no/off, whatever the case.
func ParseBool(s string) (value, ok bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "true", "1", "yes", "on":
		return true, true
	case "false", "0", "no", "off":
		return false, true
	}
	return false, false
}

func (c *Config) envBool(name string, dst *bool) {
	raw := os.Getenv(name)
	if raw == "" {
		return
	}
	v, ok := ParseBool(raw)
	if !ok {
		c.warnf("variable %s illisible (attendu : true ou false) — ignorée", name)
		return
	}
	*dst = v
}

func (c *Config) envInt(name string, dst *int, b bounds) {
	raw := strings.TrimSpace(os.Getenv(name))
	if raw == "" {
		return
	}
	n, err := strconv.Atoi(raw)
	if err != nil || !b.contains(n) {
		c.warnf("variable %s illisible ou hors limites (attendu : %s) — ignorée", name, b)
		return
	}
	*dst = n
}

func (c *Config) envFloat(name string, dst *float64) {
	raw := strings.TrimSpace(os.Getenv(name))
	if raw == "" {
		return
	}
	f, err := strconv.ParseFloat(raw, 64)
	if err != nil || !(f > 0) {
		c.warnf("variable %s illisible ou hors limites (attendu : un nombre positif) — ignorée", name)
		return
	}
	*dst = f
}
