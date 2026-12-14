package collector

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/serversupervisor/agent/internal/config"
)

// checkJournalStream explains, before logs silently never arrive, why
// collect_journal_stream cannot work: no journalctl, no permission to read the
// journal, or a spool directory the agent cannot write.
func checkJournalStream(cfg *config.Config) []DiagnosticIssue {
	var issues []DiagnosticIssue
	bin, err := exec.LookPath("journalctl")
	if err != nil {
		return append(issues, DiagnosticIssue{
			Collector: "journal_stream", Severity: DiagnosticWarning,
			Message: "journalctl introuvable dans le PATH — collect_journal_stream est activé mais ne remontera aucun log (système sans systemd ?)",
		})
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, _ := exec.CommandContext(ctx, bin, "-n", "0", "--no-pager").CombinedOutput()
	if strings.Contains(string(out), "insufficient permissions") || strings.Contains(string(out), "not seeing messages from other users") {
		issues = append(issues, DiagnosticIssue{
			Collector: "journal_stream", Severity: DiagnosticWarning,
			Message: "l'utilisateur de l'agent ne peut pas lire tout le journal — ajoutez-le au groupe systemd-journal (usermod -aG systemd-journal <utilisateur>) puis redémarrez l'agent",
		})
	}
	if err := os.MkdirAll(cfg.LogsSpoolDir, 0o700); err != nil {
		issues = append(issues, DiagnosticIssue{
			Collector: "journal_stream", Severity: DiagnosticWarning,
			Message: "répertoire tampon des logs inaccessible (" + cfg.LogsSpoolDir + ") : " + err.Error(),
		})
	} else if f, err := os.CreateTemp(cfg.LogsSpoolDir, ".probe-*"); err != nil {
		issues = append(issues, DiagnosticIssue{
			Collector: "journal_stream", Severity: DiagnosticWarning,
			Message: "répertoire tampon des logs non inscriptible (" + filepath.Clean(cfg.LogsSpoolDir) + ") : " + err.Error(),
		})
	} else {
		_ = f.Close()
		_ = os.Remove(f.Name())
	}
	return issues
}
