package collector

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/serversupervisor/agent/internal/config"
	"github.com/serversupervisor/agent/internal/logship"
)

// DiagnosticSeverity distinguishes a collector that will produce zero data
// (Error) from one that is only partially degraded (Warning), and from one that
// lacks a prerequisite of the machine nobody necessarily asked for (Info), which
// is not counted as a problem.
type DiagnosticSeverity string

const (
	DiagnosticError   DiagnosticSeverity = "error"
	DiagnosticWarning DiagnosticSeverity = "warning"
	DiagnosticInfo    DiagnosticSeverity = "info"
)

// DiagnosticIssue is one config-vs-reality mismatch found by CheckConfig —
// e.g. collect_restic: true with a resticconf path that doesn't exist. Sent
// to the server as part of the periodic report (see sender.Report.Diagnostics)
// so it can be surfaced in the UI without waiting for the feature to actually
// fail at runtime.
type DiagnosticIssue struct {
	Collector string             `json:"collector"` // e.g. "restic", "web_logs", "smart"
	Severity  DiagnosticSeverity `json:"severity"`
	Message   string             `json:"message"`
}

// CheckConfig re-validates every enabled collector's prerequisites against
// what's actually on disk/in PATH right now. It deliberately only flags
// evidence of real misconfiguration (a binary that should exist and doesn't,
// a path that's set but unreadable, globs that match nothing) — never "this
// optional field was left empty", since that's a legitimate opt-out for most
// of these features and flagging it would just be noise. Called once per
// report cycle (cheap: stat/exec.LookPath calls only, no network).
func CheckConfig(cfg *config.Config) []DiagnosticIssue {
	// Always non-nil (even when empty) — the caller sends this on every
	// report without omitempty specifically so a fixed issue clears the
	// server-side cache instead of leaving a stale warning behind.
	issues := []DiagnosticIssue{}

	for _, w := range cfg.Warnings {
		issues = append(issues, DiagnosticIssue{Collector: "config", Severity: DiagnosticWarning, Message: w})
	}

	if cfg.CollectAPT {
		if _, err := exec.LookPath("apt-get"); err != nil {
			issues = append(issues, DiagnosticIssue{
				Collector: "apt", Severity: DiagnosticWarning,
				Message: "apt-get introuvable dans le PATH — collect_apt est activé mais ne remontera aucune donnée (normal sur un système non basé sur Debian/Ubuntu)",
			})
		}
	}

	if cfg.CollectDocker {
		if os.Getenv("DOCKER_HOST") == "" {
			if _, err := os.Stat("/var/run/docker.sock"); err != nil {
				issues = append(issues, DiagnosticIssue{
					Collector: "docker", Severity: DiagnosticWarning,
					Message: "socket Docker introuvable (/var/run/docker.sock) et DOCKER_HOST non défini — collect_docker est activé mais le client échouera à se connecter",
				})
			}
		}
	}

	// Docker log shipping (on by default). A host without Docker is covered by
	// the collect_docker check above and flags nothing more here; this only
	// reports a daemon that is present but refuses the log source's API calls.
	if cfg.CollectDocker && cfg.CollectDockerLogs {
		if msg := logship.DockerError(); msg != "" && dockerEndpointPresent() {
			issues = append(issues, DiagnosticIssue{
				Collector: "docker_logs", Severity: DiagnosticWarning,
				Message: "collect_docker_logs est activé mais le démon Docker ne répond pas à la lecture des logs (permissions sur le socket, démon arrêté ?) : " + msg,
			})
		}
	}

	if cfg.CollectExposure {
		if msg := sshdLastError(); msg != "" {
			if sshdStopped() {
				issues = append(issues, DiagnosticIssue{
					Collector: "exposure", Severity: DiagnosticInfo,
					Message: "le service SSH est arrêté (/run/sshd absent) — sa politique n'est pas remontée",
				})
			} else {
				issues = append(issues, DiagnosticIssue{
					Collector: "exposure", Severity: DiagnosticWarning,
					Message: "sshd est installé mais « sshd -T » échoue — la politique SSH n'est pas remontée : " + msg,
				})
			}
		}
	}

	if cfg.CollectJournalStream {
		issues = append(issues, checkJournalStream(cfg)...)
	}

	if cfg.CollectSMART {
		if ok, detail := CheckSMARTAvailability(); !ok {
			issues = append(issues, DiagnosticIssue{Collector: "smart", Severity: DiagnosticWarning, Message: detail})
		}
	}

	if cfg.CollectCPUTemperature {
		if getCPUTemperature() <= 0 {
			issues = append(issues, DiagnosticIssue{
				Collector: "cpu_temperature", Severity: DiagnosticWarning,
				Message: "aucun capteur de température exploitable (ni /sys/class/thermal, ni /sys/class/hwmon, ni la commande sensors) — collect_cpu_temperature est activé mais ne remontera aucune donnée",
			})
		}
	}

	if cfg.CollectWebLogs {
		issues = append(issues, checkWebLogsConfig(cfg)...)
	}

	if cfg.CollectCrowdSecCorrelation && !cfg.CollectWebLogs {
		issues = append(issues, DiagnosticIssue{
			Collector: "crowdsec", Severity: DiagnosticWarning,
			Message: "collect_crowdsec_correlation est activé mais collect_web_logs ne l'est pas — la corrélation CrowdSec nécessite les logs web pour avoir des IP à vérifier",
		})
	}

	if cfg.CollectRestic {
		issues = append(issues, checkResticConfig(cfg)...)
	}

	if cfg.CollectNetworkFlows {
		if ok, reason := checkConntrackAcct(); !ok {
			issues = append(issues, DiagnosticIssue{
				Collector: "network_flows", Severity: DiagnosticInfo,
				Message: "collect_network_flows est activé mais aucun compteur d'octets par connexion n'est disponible : " + reason,
			})
		}
		// The optional L7 capture reports through its last real attempt rather
		// than a static config check: whether CAP_NET_RAW is actually granted
		// can't be known without trying to open the socket, and CheckConfig is
		// contractually side-effect-free (os.Stat/LookPath only). Empty until
		// the first cycle has tried, then self-clearing once it succeeds.
		if cfg.NetworkFlowsL7Capture {
			if reason := L7CaptureError(); reason != "" {
				issues = append(issues, DiagnosticIssue{
					Collector: "network_flows", Severity: DiagnosticWarning,
					Message: "network_flows_l7_capture est activé mais " + reason,
				})
			}
		}
	}

	return issues
}

// dockerEndpointPresent reports whether a Docker endpoint is configured or its
// default socket exists, i.e. whether a connection failure is a problem rather
// than the absence of Docker on the host.
func dockerEndpointPresent() bool {
	if os.Getenv("DOCKER_HOST") != "" {
		return true
	}
	_, err := os.Stat("/var/run/docker.sock")
	return err == nil
}

func checkWebLogsConfig(cfg *config.Config) []DiagnosticIssue {
	var issues []DiagnosticIssue
	if len(expandGlobs(cfg.WebLogGlobs())) == 0 {
		issues = append(issues, DiagnosticIssue{
			Collector: "web_logs", Severity: DiagnosticWarning,
			Message: "aucun fichier de log ne correspond aux motifs configurés (web_logs_log_paths) — collect_web_logs est activé mais ne trouvera rien à analyser",
		})
	}
	if cfg.WebLogsCursorFile != "" {
		if _, err := os.Stat(filepath.Dir(cfg.WebLogsCursorFile)); err != nil {
			issues = append(issues, DiagnosticIssue{
				Collector: "web_logs", Severity: DiagnosticWarning,
				Message: fmt.Sprintf("le dossier du fichier curseur n'existe pas : %s", filepath.Dir(cfg.WebLogsCursorFile)),
			})
		}
	}
	return issues
}

// checkResticConfig covers exactly the failure mode reported in the field:
// collect_restic: true with the rest of the restic_* keys left at their
// empty/default value — silently produces no passive status and no working
// manual/scheduled backup, with nothing surfaced until the first attempt.
func checkResticConfig(cfg *config.Config) []DiagnosticIssue {
	var issues []DiagnosticIssue

	bin := cfg.ResticBin
	if bin == "" {
		bin = "restic"
	}
	if _, err := exec.LookPath(bin); err != nil {
		if _, statErr := os.Stat(bin); statErr != nil {
			issues = append(issues, DiagnosticIssue{
				Collector: "restic", Severity: DiagnosticError,
				Message: fmt.Sprintf("binaire restic introuvable (%s) — ni dans le PATH, ni à ce chemin absolu", bin),
			})
		}
	}

	if cfg.ResticConfPath == "" {
		issues = append(issues, DiagnosticIssue{
			Collector: "restic", Severity: DiagnosticError,
			Message: "restic_conf_path n'est pas configuré — les identifiants du dépôt/backend ne seront jamais chargés, aucun statut ni backup ne fonctionnera",
		})
	} else if _, err := os.Stat(cfg.ResticConfPath); err != nil {
		issues = append(issues, DiagnosticIssue{
			Collector: "restic", Severity: DiagnosticError,
			Message: fmt.Sprintf("resticconf introuvable : %s", cfg.ResticConfPath),
		})
	}

	if cfg.ResticRunScriptPath == "" {
		issues = append(issues, DiagnosticIssue{
			Collector: "restic", Severity: DiagnosticWarning,
			Message: "restic_run_script_path n'est pas configuré — le déclenchement manuel/planifié de backup sera indisponible (le monitoring passif fonctionne quand même)",
		})
	} else if info, err := os.Stat(cfg.ResticRunScriptPath); err != nil {
		issues = append(issues, DiagnosticIssue{
			Collector: "restic", Severity: DiagnosticWarning,
			Message: fmt.Sprintf("run_backup.sh introuvable : %s", cfg.ResticRunScriptPath),
		})
	} else if info.Mode()&0o111 == 0 {
		issues = append(issues, DiagnosticIssue{
			Collector: "restic", Severity: DiagnosticWarning,
			Message: fmt.Sprintf("run_backup.sh n'est pas exécutable (chmod +x manquant) : %s", cfg.ResticRunScriptPath),
		})
	}

	if cfg.ResticProfileConfigPath != "" {
		if _, err := os.Stat(cfg.ResticProfileConfigPath); err != nil {
			issues = append(issues, DiagnosticIssue{
				Collector: "restic", Severity: DiagnosticWarning,
				Message: fmt.Sprintf("resticprofile.yaml introuvable : %s — les sélecteurs de profil/groupe resteront vides", cfg.ResticProfileConfigPath),
			})
		}
	}

	return issues
}
