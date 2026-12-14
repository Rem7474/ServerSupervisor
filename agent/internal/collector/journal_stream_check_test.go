package collector

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/serversupervisor/agent/internal/config"
)

func fakeJournalctl(t *testing.T, output string) string {
	t.Helper()
	bin := t.TempDir()
	script := "#!/bin/sh\necho '" + output + "'\n"
	if err := os.WriteFile(filepath.Join(bin, "journalctl"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return bin
}

func TestCheckJournalStream(t *testing.T) {
	cfg := &config.Config{LogsSpoolDir: filepath.Join(t.TempDir(), "spool")}

	t.Setenv("PATH", t.TempDir()) // no journalctl at all
	if got := checkJournalStream(cfg); len(got) != 1 || !strings.Contains(got[0].Message, "journalctl introuvable") {
		t.Fatalf("missing binary: %+v", got)
	}

	t.Setenv("PATH", fakeJournalctl(t, "Hint: You are currently not seeing messages from other users and the system. insufficient permissions"))
	got := checkJournalStream(cfg)
	if len(got) != 1 || !strings.Contains(got[0].Message, "systemd-journal") {
		t.Fatalf("permission hint: %+v", got)
	}

	t.Setenv("PATH", fakeJournalctl(t, "-- No entries --"))
	if got := checkJournalStream(cfg); len(got) != 0 {
		t.Fatalf("healthy setup reported issues: %+v", got)
	}

	blocker := filepath.Join(t.TempDir(), "file")
	_ = os.WriteFile(blocker, []byte("x"), 0o600)
	bad := &config.Config{LogsSpoolDir: filepath.Join(blocker, "spool")}
	if got := checkJournalStream(bad); len(got) != 1 || !strings.Contains(got[0].Message, "tampon") {
		t.Fatalf("unwritable spool: %+v", got)
	}
}
