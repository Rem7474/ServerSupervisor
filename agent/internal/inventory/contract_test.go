package inventory

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"testing"
	"time"
)

var updateGolden = flag.Bool("update", false, "regenerate the protocol golden fixture")

const goldenPath = "../../../protocol/agent_inventory.golden.json"

// TestInventoryContractGolden pins the wire format: every field the agent can
// send is set, and the server decodes the same file refusing unknown fields.
func TestInventoryContractGolden(t *testing.T) {
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	yes := true
	got, err := json.MarshalIndent(Report{
		Schema: schemaVersion, AgentVersion: "1.0.0",
		Sections: []Section{
			{Name: "reboot", Status: statusOK, Source: "s", CollectedAt: at,
				Details: Details{RebootRequired: &yes, RebootPackages: []string{"linux-image"}, ListsUpdatedAt: &at, SharedKernel: true}},
			{Name: "containers", Status: statusOK, Source: "s", CollectedAt: at, Components: []Component{
				{Kind: "container", Name: "web", Version: "1.2.3", Image: "nginx", Tag: "stable", Digest: "sha256:abc"}}},
			{Name: "security_updates", Status: statusOK, Source: "s", CollectedAt: at, Components: []Component{
				{Kind: "security_update", Name: "openssl", Arch: "amd64", Version: "3.0.3", InstalledVersion: "3.0.2"}}},
			{Name: "apps", Status: statusOK, Source: "s", CollectedAt: at, Components: []Component{
				{Kind: "app", Scope: "nextcloud", Name: "mail", UnknownReason: "no version"}}},
			{Name: "packages", Status: statusUnknown, Reason: "dpkg-query timed out", Source: "s", CollectedAt: at},
		},
	}, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	got = append(got, '\n')
	if *updateGolden {
		if err := os.WriteFile(goldenPath, got, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(goldenPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(bytes.ReplaceAll(want, []byte("\r\n"), []byte("\n")), got) {
		t.Errorf("wire format changed; regenerate with: go test ./internal/inventory -run TestInventoryContractGolden -update\n%s", got)
	}
}
