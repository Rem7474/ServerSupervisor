package config

import (
	"reflect"
	"strings"
	"testing"
)

const validHeader = "server_url: http://s\napi_key: k\n"

func load(t *testing.T, body string) *Config {
	t.Helper()
	cfg, err := Load(writeConfig(t, body))
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

// warningAbout returns the one warning that names what, or fails.
func warningAbout(t *testing.T, cfg *Config, what string) {
	t.Helper()
	for _, w := range cfg.Warnings {
		if strings.Contains(w, what) {
			return
		}
	}
	t.Errorf("no warning about %q in %q", what, cfg.Warnings)
}

func TestLoadOfACorrectFileWarnsOfNothing(t *testing.T) {
	cfg := load(t, validHeader+"log_level: WARN\nlog_format: json\nreport_interval: 5\njournal_min_priority: 0\n")
	if len(cfg.Warnings) != 0 || cfg.ReportInterval != 5 || cfg.JournalMinPriority != 0 || cfg.LogLevel != "WARN" {
		t.Errorf("got %+v, warnings %q", cfg, cfg.Warnings)
	}
}

func TestLoadReplacesWhatCannotBeUsedByTheDefault(t *testing.T) {
	def := defaultConfig()
	for _, body := range []string{"0", "-10", "4", "90000", "10000000000"} {
		cfg := load(t, validHeader+"report_interval: "+body+"\n")
		if cfg.ReportInterval != def.ReportInterval {
			t.Errorf("report_interval %s kept as %d", body, cfg.ReportInterval)
		}
		warningAbout(t, cfg, "report_interval")
	}

	cfg := load(t, validHeader+`max_report_body_bytes: 0
web_logs_tail_lines: -1
web_logs_top_n: 0
web_logs_requests_limit: 0
network_flows_top_n: 0
journal_min_priority: 8
journal_buffer_max_mb: 0
restic_progress_fps: 0
restic_backup_idle_timeout_minutes: 0
log_level: verbos
log_format: xml
`)
	for _, key := range []string{"max_report_body_bytes", "web_logs_tail_lines", "web_logs_top_n", "web_logs_requests_limit",
		"network_flows_top_n", "journal_min_priority", "journal_buffer_max_mb", "restic_progress_fps",
		"restic_backup_idle_timeout_minutes", "log_level", "log_format"} {
		warningAbout(t, cfg, key)
	}
	cfg.Warnings = nil
	want := defaultConfig()
	want.ServerURL, want.APIKey = "http://s", "k"
	if !reflect.DeepEqual(cfg, want) {
		t.Errorf("got %+v", cfg)
	}
}

func TestLoadReportsKeysThatSetNothing(t *testing.T) {
	pasted := "ssk_" + strings.Repeat("a1b2c3d4", 6)
	cfg := load(t, validHeader+"colect_smart: true\napt_auto_update_on_start: true\n"+pasted+": x\n")
	warningAbout(t, cfg, `"colect_smart"`)
	warningAbout(t, cfg, "apt_auto_update_on_start n'existe plus")
	if len(cfg.Warnings) != 3 {
		t.Errorf("warnings = %q", cfg.Warnings)
	}
	if strings.Contains(strings.Join(cfg.Warnings, " "), pasted) {
		t.Errorf("a long key is quoted whole: %q", cfg.Warnings)
	}
}

func TestLoadReportsExampleValues(t *testing.T) {
	example := DefaultConfigFile()
	cfg := load(t, example)
	warningAbout(t, cfg, "server_url")
	warningAbout(t, cfg, "api_key")
	if len(cfg.Warnings) != 2 {
		t.Errorf("the generated file has other problems: %q", cfg.Warnings)
	}
}

func TestEnvBooleans(t *testing.T) {
	for _, v := range []string{"true", "True", "1", "YES", "on", " on "} {
		t.Setenv("SUPERVISOR_COLLECT_SMART", v)
		if cfg := load(t, validHeader); !cfg.CollectSMART || len(cfg.Warnings) != 0 {
			t.Errorf("%q: smart=%v warnings=%q", v, cfg.CollectSMART, cfg.Warnings)
		}
	}
	for _, v := range []string{"false", "False", "0", "no", "OFF"} {
		t.Setenv("SUPERVISOR_COLLECT_SMART", v)
		if cfg := load(t, validHeader+"collect_smart: true\n"); cfg.CollectSMART || len(cfg.Warnings) != 0 {
			t.Errorf("%q: smart=%v warnings=%q", v, cfg.CollectSMART, cfg.Warnings)
		}
	}
	// Unreadable: the file keeps the last word, either way.
	t.Setenv("SUPERVISOR_COLLECT_SMART", "enabled")
	for _, file := range []bool{true, false} {
		body := validHeader + "collect_smart: false\n"
		if file {
			body = validHeader + "collect_smart: true\n"
		}
		cfg := load(t, body)
		if cfg.CollectSMART != file {
			t.Errorf("file value %v lost", file)
		}
		warningAbout(t, cfg, "SUPERVISOR_COLLECT_SMART")
	}
}

func TestEnvNumbersKeepTheFileValueWhenUnreadable(t *testing.T) {
	secretish := "hunter" + "2-value"
	t.Setenv("SUPERVISOR_REPORT_INTERVAL", secretish)
	t.Setenv("SUPERVISOR_JOURNAL_MIN_PRIORITY", "9")
	t.Setenv("SUPERVISOR_RESTIC_PROGRESS_FPS", "fast")
	cfg := load(t, validHeader+"report_interval: 60\njournal_min_priority: 3\nrestic_progress_fps: 2\n")
	if cfg.ReportInterval != 60 || cfg.JournalMinPriority != 3 || cfg.ResticProgressFPS != 2 {
		t.Errorf("got %d %d %g", cfg.ReportInterval, cfg.JournalMinPriority, cfg.ResticProgressFPS)
	}
	warningAbout(t, cfg, "SUPERVISOR_REPORT_INTERVAL")
	warningAbout(t, cfg, "SUPERVISOR_JOURNAL_MIN_PRIORITY")
	warningAbout(t, cfg, "SUPERVISOR_RESTIC_PROGRESS_FPS")
	if strings.Contains(strings.Join(cfg.Warnings, " "), secretish) {
		t.Errorf("a value is quoted: %q", cfg.Warnings)
	}
}

// Every key has a variable of its name.
func TestEveryKeyHasAVariable(t *testing.T) {
	def := reflect.ValueOf(*defaultConfig())
	for i := range def.NumField() {
		key := def.Type().Field(i).Tag.Get("yaml")
		if key == "-" {
			continue
		}
		t.Run(key, func(t *testing.T) {
			var value string
			switch def.Field(i).Kind() {
			case reflect.Bool:
				value = map[bool]string{true: "false", false: "true"}[def.Field(i).Bool()]
			case reflect.Int:
				value = "7"
			case reflect.Float64:
				value = "3"
			default:
				value = "from-env"
			}
			switch key {
			case "log_level":
				value = "debug"
			case "log_format":
				value = "json"
			}
			const body = validHeader + "inventory_token: t\n"
			before := reflect.ValueOf(*load(t, body)).Field(i).Interface()
			t.Setenv("SUPERVISOR_"+strings.ToUpper(key), value)
			after := reflect.ValueOf(*load(t, body)).Field(i).Interface()
			if reflect.DeepEqual(before, after) {
				t.Errorf("SUPERVISOR_%s changes nothing", strings.ToUpper(key))
			}
		})
	}
}

func TestParseErrorDoesNotQuoteTheValue(t *testing.T) {
	value := "not-a-" + "number-s3cret"
	_, err := Load(writeConfig(t, validHeader+"report_interval: "+value+"\n"))
	if err == nil || !strings.Contains(err.Error(), "line 3") || strings.Contains(err.Error(), "s3cret") {
		t.Errorf("err = %v", err)
	}
}
