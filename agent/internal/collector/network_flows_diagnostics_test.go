//go:build linux

package collector

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/serversupervisor/agent/internal/config"
)

func TestCheckConfig_MissingConntrackAccountingIsInformation(t *testing.T) {
	dir := t.TempDir()
	original := conntrackAcctPath
	t.Cleanup(func() { conntrackAcctPath = original })
	for name, content := range map[string]string{"disabled": "0\n", "no module": "", "enabled": "1\n"} {
		conntrackAcctPath = filepath.Join(dir, name)
		if content != "" {
			if err := os.WriteFile(conntrackAcctPath, []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		issues := CheckConfig(&config.Config{CollectNetworkFlows: true})
		if name == "enabled" {
			if len(issues) != 0 {
				t.Errorf("%s: %+v", name, issues)
			}
		} else if len(issues) != 1 || issues[0].Severity != DiagnosticInfo {
			t.Errorf("%s: %+v", name, issues)
		}
	}
}
