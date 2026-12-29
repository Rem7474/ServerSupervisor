package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/serversupervisor/agent/internal/config"
	"github.com/serversupervisor/agent/internal/sender"
)

// fakeUnitTools puts a systemd-run running script and a journalctl on PATH,
// and returns the file holding the arguments systemd-run received.
func fakeUnitTools(t *testing.T, script string) string {
	t.Helper()
	dir := t.TempDir()
	argsFile := filepath.Join(dir, "args")
	for name, body := range map[string]string{
		"systemd-run": "printf '%s\\n' \"$@\" > '" + argsFile + "'\n" + script,
		"journalctl":  "echo 'failed to load config: no such file'",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+body+"\n"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return argsFile
}

func watchUpdate(t *testing.T, script, configPath string) ([]sender.CommandResult, string) {
	t.Helper()
	argsFile := fakeUnitTools(t, script)

	var results []sender.CommandResult
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		var result sender.CommandResult
		if err := json.NewDecoder(r.Body).Decode(&result); err != nil {
			t.Error(err)
		}
		results = append(results, result)
	}))
	t.Cleanup(server.Close)

	s := sender.New(&config.Config{ServerURL: server.URL, APIKey: "key"})
	watch, err := launchAgentUpdate(s, sender.PendingCommand{ID: "cmd_1", Payload: `{"version":"1.2.3"}`}, configPath)
	if err != nil {
		t.Fatal(err)
	}
	watch()

	args, err := os.ReadFile(argsFile)
	if err != nil {
		t.Fatal(err)
	}
	return results, string(args)
}

func TestLaunchAgentUpdateReportsASilentFailure(t *testing.T) {
	results, _ := watchUpdate(t, "echo 'Failed to start transient service unit' >&2\nexit 1", "/etc/serversupervisor/agent.yaml")

	if len(results) != 1 {
		t.Fatalf("results = %d, want 1", len(results))
	}
	got := results[0]
	if got.CommandID != "cmd_1" || got.Status != "failed" {
		t.Errorf("result = %s %s, want cmd_1 failed", got.CommandID, got.Status)
	}
	for _, want := range []string{"exit status 1", "Failed to start transient service unit", "failed to load config"} {
		if !strings.Contains(got.Output, want) {
			t.Errorf("output %q does not contain %q", got.Output, want)
		}
	}
}

func TestLaunchAgentUpdateStaysQuiet(t *testing.T) {
	for name, script := range map[string]string{
		"success":                    "exit 0",
		"failure reported by helper": "exit 3",
		"stopped with the old agent": "kill -TERM $$",
	} {
		t.Run(name, func(t *testing.T) {
			if results, _ := watchUpdate(t, script, "/etc/serversupervisor/agent.yaml"); len(results) != 0 {
				t.Errorf("results = %+v, want none", results)
			}
		})
	}
}

func TestLaunchAgentUpdateGivesTheHelperAnAbsoluteConfigPath(t *testing.T) {
	_, args := watchUpdate(t, "exit 0", "agent.yaml")

	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if want := "--config\n" + filepath.Join(cwd, "agent.yaml") + "\n"; !strings.Contains(args, want) {
		t.Errorf("args %q do not contain %q", args, want)
	}
	if !strings.Contains(args, "--wait\n") {
		t.Errorf("args %q do not contain --wait", args)
	}
}

func TestFinalizeUpdateFailureMarksWhatTheServerKnows(t *testing.T) {
	for name, tc := range map[string]struct {
		status   int
		reported bool
	}{
		"server answers": {http.StatusOK, true},
		"server refuses": {http.StatusInternalServerError, false},
	} {
		t.Run(name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tc.status)
			}))
			defer server.Close()

			s := sender.New(&config.Config{ServerURL: server.URL, APIKey: "key"})
			cause := errors.New("download failed")
			err := finalizeUpdateFailure(s, t.Context(), "cmd_1", func(string, ...any) {}, cause)
			if !errors.Is(err, cause) {
				t.Errorf("err %v does not wrap the cause", err)
			}
			if got := errors.Is(err, errUpdateReported); got != tc.reported {
				t.Errorf("reported = %v, want %v", got, tc.reported)
			}
		})
	}
}
