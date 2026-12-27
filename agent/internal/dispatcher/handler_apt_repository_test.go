package dispatcher

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/serversupervisor/agent/internal/aptrepo"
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

type fakeRepos struct {
	j          *journal
	fixErr     error
	refreshErr error
}

func (f fakeRepos) Observe(context.Context, string) {}
func (f fakeRepos) Invalidate()                     {}

func (f fakeRepos) Refresh(context.Context) (*aptrepo.Report, error) {
	if f.refreshErr != nil {
		return nil, f.refreshErr
	}
	return &aptrepo.Report{}, nil
}

func (f fakeRepos) Fix(_ context.Context, id, fix string, env aptrepo.Env) error {
	f.j.add("fix " + id + " " + fix)
	env.Update()
	env.Log("changed docker.list")
	return f.fixErr
}

func repair(t *testing.T, repos fakeRepos, fastErr error) (result map[string]any, events []string) {
	t.Helper()
	var j journal
	s := j.server(t)
	d := j.dispatcher(aptCfg(), "Hit:1 http://a.invalid jammy InRelease\n", nil, fastErr)
	repos.j = &j
	d.repos = repos
	d.Process(s, []sender.PendingCommand{{ID: "1", Module: "apt", Action: "repair_repository",
		Payload: `{"problem_id":"0123456789abcdef","fix":"disable"}`}})
	return j.body("/api/agent/command/result"), j.list()
}

// The result carries what was done and a fresh reading, so that the server does
// not wait for the next report to drop a corrected problem.
func TestARepairReportsItsOutputAndTheNewReading(t *testing.T) {
	result, events := repair(t, fakeRepos{}, nil)
	if result["status"] != "completed" || result["apt_repositories"] == nil || result["apt_status"] == nil {
		t.Errorf("%v", result)
	}
	output, _ := result["output"].(string)
	if !strings.Contains(output, "Hit:1") || !strings.Contains(output, "changed docker.list") {
		t.Errorf("output %q", output)
	}
	if len(events) < 2 || events[0] != "fix 0123456789abcdef disable" || events[1] != "apt-get update" {
		t.Errorf("%q", events)
	}
}

func TestARefusedRepairIsAFailureThatSaysWhy(t *testing.T) {
	result, _ := repair(t, fakeRepos{fixErr: aptrepo.ErrChanged}, nil)
	output, _ := result["output"].(string)
	if result["status"] != "failed" || !strings.Contains(output, "ERROR: "+aptrepo.ErrChanged.Error()) {
		t.Errorf("%v", result)
	}
}

// An unreadable state is left out rather than reported as empty: the server
// then keeps the last one it has.
func TestARepairLeavesOutWhatItCannotRead(t *testing.T) {
	result, _ := repair(t, fakeRepos{refreshErr: errors.New("no lists")}, errors.New("dpkg is locked"))
	if result["status"] != "completed" || result["apt_repositories"] != nil || result["apt_status"] != nil {
		t.Errorf("%v", result)
	}
}
