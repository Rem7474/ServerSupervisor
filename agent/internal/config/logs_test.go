package config

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func writeConfig(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLoadLogShippingDefaultsAreOffForJournald(t *testing.T) {
	cfg, err := Load(writeConfig(t, "server_url: http://s\napi_key: k\n"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.CollectJournalStream {
		t.Error("journald streaming must be opt-in")
	}
	if cfg.JournalMinPriority != 6 || cfg.JournalBufferMaxMB != 64 || cfg.LogsSpoolDir != "/var/lib/serversupervisor/logs-spool" {
		t.Errorf("defaults = %d %d %q", cfg.JournalMinPriority, cfg.JournalBufferMaxMB, cfg.LogsSpoolDir)
	}
}

// Docker log shipping is on for a config file that does not mention it (older
// agent.yaml, install.sh output); only an explicit false or the environment
// turns it off.
func TestLoadDockerLogsOnByDefaultUnlessDisabled(t *testing.T) {
	load := func(body string) *Config {
		t.Helper()
		cfg, err := Load(writeConfig(t, "server_url: http://s\napi_key: k\n"+body))
		if err != nil {
			t.Fatal(err)
		}
		return cfg
	}
	if !load("").CollectDockerLogs {
		t.Error("missing key must keep the default (true)")
	}
	if load("collect_docker_logs: false\n").CollectDockerLogs {
		t.Error("explicit false must be honoured")
	}
	t.Setenv("SUPERVISOR_COLLECT_DOCKER_LOGS", "false")
	if load("").CollectDockerLogs {
		t.Error("environment override must disable it")
	}
}

func TestLoadLogShippingFromYAMLAndEnvOverride(t *testing.T) {
	p := writeConfig(t, `server_url: http://s
api_key: k
collect_journal_stream: false
journal_min_priority: 4
journal_units_exclude: [cron.service, "docker-*"]
logs_spool_dir: /tmp/spool
`)
	t.Setenv("SUPERVISOR_COLLECT_JOURNAL_STREAM", "true")
	cfg, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.CollectJournalStream {
		t.Error("the environment must override the file")
	}
	if cfg.JournalMinPriority != 4 || cfg.LogsSpoolDir != "/tmp/spool" {
		t.Errorf("file values lost: %d %q", cfg.JournalMinPriority, cfg.LogsSpoolDir)
	}
	if !reflect.DeepEqual(cfg.JournalUnitsExclude, []string{"cron.service", "docker-*"}) {
		t.Errorf("exclude = %v", cfg.JournalUnitsExclude)
	}
}

func TestLoadReportsMissingAndMalformedFiles(t *testing.T) {
	if _, err := Load(filepath.Join(t.TempDir(), "nope.yaml")); err == nil {
		t.Error("a missing file must fail")
	}
	if _, err := Load(writeConfig(t, "server_url: [unclosed")); err == nil {
		t.Error("malformed YAML must fail")
	}
}
