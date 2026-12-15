package proxmox

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/models"
	"github.com/serversupervisor/server/internal/proxmoxclient"
	"github.com/serversupervisor/server/internal/pvefirewall"
)

func snapRow(kind, ref string, s pvefirewall.Snapshot) database.PVEFirewallSnapshot {
	b, _ := json.Marshal(s.Normalize())
	return database.PVEFirewallSnapshot{ConnectionID: "c1", ScopeKind: kind, ScopeRef: ref, Data: b, Hash: s.Hash(), AccessStatus: "ok", FetchedAt: time.Now(), ChangedAt: time.Now()}
}

func fwOn() *proxmoxclient.PVEFirewallOptions {
	one := proxmoxclient.FlexInt(1)
	return &proxmoxclient.PVEFirewallOptions{Enable: &one}
}

func fwSvc(rows ...database.PVEFirewallSnapshot) (*Service, *fakeRepo) {
	repo := &fakeRepo{
		connByID: map[string]*models.ProxmoxConnection{"c1": {ID: "c1", Name: "home"}},
		fwSnaps:  rows,
	}
	return newSvc(repo), repo
}

func TestFirewallOverviewScopesAndFindings(t *testing.T) {
	guest := pvefirewall.Snapshot{Options: fwOn(), NICs: map[string]bool{"net0": true},
		Rules: []proxmoxclient.PVEFirewallRule{{Type: "in", Action: "ACCEPT", Enable: 1, Proto: "tcp", Dport: "2375"}}}
	failed := database.PVEFirewallSnapshot{ConnectionID: "c1", ScopeKind: "node", ScopeRef: "pve", AccessStatus: "forbidden", AccessError: "HTTP 403"}
	svc, _ := fwSvc(snapRow("cluster", "", pvefirewall.Snapshot{Options: fwOn()}), snapRow("lxc", "pve/101", guest), failed)

	out, err := svc.FirewallOverview(context.Background(), "c1")
	if err != nil || len(out) != 1 {
		t.Fatalf("out=%+v err=%v", out, err)
	}
	by := map[string]FirewallScopeStatus{}
	for _, s := range out[0].Scopes {
		by[s.Kind+":"+s.Ref] = s
	}
	if st := by["lxc:pve/101"]; st.Enabled == nil || !*st.Enabled {
		t.Fatalf("readable enabled guest: %+v", st)
	}
	if st := by["node:pve"]; st.Enabled != nil || st.AccessStatus != "forbidden" || st.AccessError != "HTTP 403" {
		t.Fatalf("unreadable scope must not report enabled=false: %+v", st)
	}
	codes := map[string]bool{}
	for _, f := range out[0].Findings {
		codes[f.Code] = true
	}
	if !codes[pvefirewall.FindingSensitiveOpen] || !codes[pvefirewall.FindingUnreadable] {
		t.Fatalf("findings: %+v", out[0].Findings)
	}
}

func TestFirewallOverviewUnknownConnectionAndEmptyList(t *testing.T) {
	svc, _ := fwSvc()
	if _, err := svc.FirewallOverview(context.Background(), "nope"); status(err) != 404 {
		t.Fatalf("want 404, got %v", err)
	}
	// All connections: the fake lists none, the result is an empty array, not nil.
	out, err := svc.FirewallOverview(context.Background(), "")
	if err != nil || out == nil || len(out) != 0 {
		t.Fatalf("out=%v err=%v", out, err)
	}
}

func TestFirewallOverviewRowWithoutDataIsUnreadable(t *testing.T) {
	// An "ok" row that never got data (hash empty) must not read as a firewall.
	svc, _ := fwSvc(database.PVEFirewallSnapshot{ConnectionID: "c1", ScopeKind: "cluster", AccessStatus: "ok"})
	out, _ := svc.FirewallOverview(context.Background(), "c1")
	if out[0].Scopes[0].AccessStatus != "error" || out[0].Scopes[0].Enabled != nil {
		t.Fatalf("got %+v", out[0].Scopes[0])
	}
}

func TestFirewallChangesDecodesDiff(t *testing.T) {
	svc, repo := fwSvc()
	repo.fwChanges = []database.PVEFirewallChange{
		{ID: 1, ScopeKind: "lxc", ScopeRef: "pve/101", Diff: json.RawMessage(`[{"kind":"rule_added","ref":"in ACCEPT"}]`)},
		{ID: 2, ScopeKind: "node", ScopeRef: "pve", Diff: json.RawMessage(`not json`)},
	}
	out, err := svc.FirewallChanges(context.Background(), "c1", 10)
	if err != nil || len(out) != 2 {
		t.Fatalf("out=%+v err=%v", out, err)
	}
	if len(out[0].Changes) != 1 || out[0].Changes[0].Kind != "rule_added" {
		t.Fatalf("got %+v", out[0])
	}
	if out[1].Changes == nil || len(out[1].Changes) != 0 {
		t.Fatalf("malformed diff must list as empty: %+v", out[1])
	}
	if _, err := svc.FirewallChanges(context.Background(), "nope", 10); status(err) != 404 {
		t.Fatalf("want 404, got %v", err)
	}
}

func TestFirewallEvaluate(t *testing.T) {
	guest := pvefirewall.Snapshot{Options: fwOn(), NICs: map[string]bool{"net0": true},
		Rules: []proxmoxclient.PVEFirewallRule{{Type: "in", Action: "ACCEPT", Enable: 1, Source: "192.168.1.100", Proto: "tcp", Dport: "80"}}}
	svc, repo := fwSvc(snapRow("cluster", "", pvefirewall.Snapshot{Options: fwOn()}), snapRow("lxc", "pve/101", guest))
	ctx := context.Background()

	ev, err := svc.FirewallEvaluate(ctx, "c1", "pve/101", "192.168.1.100", "TCP", 80)
	if err != nil || ev.Verdict.Result != pvefirewall.ResultAllowed {
		t.Fatalf("ev=%+v err=%v", ev, err)
	}
	ev, _ = svc.FirewallEvaluate(ctx, "c1", "pve/101", "192.168.1.9", "tcp", 80)
	if ev.Verdict.Result != pvefirewall.ResultDenied {
		t.Fatalf("got %+v", ev.Verdict)
	}
	if ev, _ = svc.FirewallEvaluate(ctx, "c1", "pve/101", "192.168.1.9", "icmp", 99); ev.Query["dport"] != 0 {
		t.Fatalf("icmp has no port: %+v", ev.Query)
	}

	for name, args := range map[string][4]any{
		"bad ip":    {"pve/101", "not-an-ip", "tcp", 80},
		"bad proto": {"pve/101", "1.1.1.1", "sctp", 80},
		"bad port":  {"pve/101", "1.1.1.1", "tcp", 0},
	} {
		if _, err := svc.FirewallEvaluate(ctx, "c1", args[0].(string), args[1].(string), args[2].(string), args[3].(int)); status(err) != 400 {
			t.Errorf("%s: want 400, got %v", name, err)
		}
	}
	if _, err := svc.FirewallEvaluate(ctx, "c1", "pve/999", "1.1.1.1", "tcp", 80); status(err) != 404 {
		t.Fatalf("unknown guest: %v", err)
	}
	if _, err := svc.FirewallEvaluate(ctx, "nope", "pve/101", "1.1.1.1", "tcp", 80); status(err) != 404 {
		t.Fatalf("unknown connection: %v", err)
	}

	// Unreadable datacenter: no honest verdict.
	repo.fwSnaps[0].AccessStatus = "forbidden"
	if ev, _ = svc.FirewallEvaluate(ctx, "c1", "pve/101", "192.168.1.100", "tcp", 80); ev.Verdict.Result != pvefirewall.ResultUnknown {
		t.Fatalf("got %+v", ev.Verdict)
	}
}

func TestFirewallScopeReturnsConfigurationOnlyWhenReadable(t *testing.T) {
	guest := pvefirewall.Snapshot{Options: fwOn(), NICs: map[string]bool{"net0": true},
		Rules: []proxmoxclient.PVEFirewallRule{{Type: "in", Action: "ACCEPT", Enable: 1, Proto: "tcp", Dport: "22"}}}
	failed := database.PVEFirewallSnapshot{ConnectionID: "c1", ScopeKind: "node", ScopeRef: "pve", AccessStatus: "forbidden", AccessError: "HTTP 403"}
	svc, _ := fwSvc(snapRow("lxc", "pve/101", guest), failed)
	ctx := context.Background()

	d, err := svc.FirewallScope(ctx, "c1", "lxc", "pve/101")
	if err != nil || d.Snapshot == nil || len(d.Snapshot.Rules) != 1 || d.Enabled == nil || !*d.Enabled {
		t.Fatalf("readable scope: %+v err=%v", d, err)
	}
	d, err = svc.FirewallScope(ctx, "c1", "node", "pve")
	if err != nil || d.Snapshot != nil || d.Enabled != nil || d.AccessStatus != "forbidden" {
		t.Fatalf("unreadable scope must carry no configuration: %+v err=%v", d, err)
	}
	if _, err := svc.FirewallScope(ctx, "c1", "lxc", "pve/999"); status(err) != 404 {
		t.Fatalf("unknown scope: want 404, got %v", err)
	}
	if _, err := svc.FirewallScope(ctx, "nope", "lxc", "pve/101"); status(err) != 404 {
		t.Fatalf("unknown connection: want 404, got %v", err)
	}
}
