package dispatcher

import (
	"testing"

	"github.com/serversupervisor/agent/internal/sender"
)

// The server names a problem and a correction, nothing else: whatever else a
// request carries refuses it.
func TestParseRepairAcceptsOnlyAProblemAndAKnownFix(t *testing.T) {
	const good = `{"problem_id":"0123456789abcdef","fix":"disable"}`
	if req, err := parseRepair(good); err != nil || req.Fix != "disable" {
		t.Fatalf("%+v %v", req, err)
	}
	for name, payload := range map[string]string{
		"empty":            "",
		"suite added":      `{"problem_id":"0123456789abcdef","fix":"replace_suite","suite":"noble"}`,
		"path added":       `{"problem_id":"0123456789abcdef","fix":"disable","file":"/etc/shadow"}`,
		"unknown fix":      `{"problem_id":"0123456789abcdef","fix":"trust"}`,
		"identifier shape": `{"problem_id":"../../etc","fix":"disable"}`,
		"two documents":    good + good,
	} {
		if _, err := parseRepair(payload); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestRepairIsRefusedWithoutTrackedRepositories(t *testing.T) {
	var j journal
	s := j.server(t)
	d := j.dispatcher(aptCfg(), "", nil, nil)
	d.Process(s, []sender.PendingCommand{{ID: "1", Module: "apt", Action: "repair_repository",
		Payload: `{"problem_id":"0123456789abcdef","fix":"disable"}`}})
	result := j.body("/api/agent/command/result")
	if result["status"] != "failed" || len(j.list()) != 1 {
		t.Errorf("%v %q", result, j.list())
	}
}
