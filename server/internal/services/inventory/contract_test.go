package inventory

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"

	"github.com/serversupervisor/server/internal/models"
)

// TestAgentInventoryContract is the server half of the wire contract: it reads
// the file the agent module generates, as strictly as the endpoint does.
func TestAgentInventoryContract(t *testing.T) {
	data, err := os.ReadFile("../../../../protocol/agent_inventory.golden.json")
	if err != nil {
		t.Fatal(err)
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var r models.InventoryReport
	if err := dec.Decode(&r); err != nil {
		t.Fatalf("the agent sends a field the server does not know: %v", err)
	}
	if err := Validate(&r, now); err != nil {
		t.Fatal(err)
	}
}
