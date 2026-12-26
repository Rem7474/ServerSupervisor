package exposure

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/models"
	"github.com/serversupervisor/server/internal/proxmoxclient"
	"github.com/serversupervisor/server/internal/pvefirewall"
)

type fakeFWRepo struct {
	refs    []database.GuestFirewallRef
	refsErr error
	snaps   []database.PVEFirewallSnapshot
}

func (f *fakeFWRepo) ListConfirmedGuestFirewallRefs(context.Context) ([]database.GuestFirewallRef, error) {
	return f.refs, f.refsErr
}
func (f *fakeFWRepo) ListPVEFirewallSnapshots(context.Context, string) ([]database.PVEFirewallSnapshot, error) {
	return f.snaps, nil
}

func fwSnap(t *testing.T, kind, ref, access string, s pvefirewall.Snapshot) database.PVEFirewallSnapshot {
	t.Helper()
	data, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	return database.PVEFirewallSnapshot{ScopeKind: kind, ScopeRef: ref, AccessStatus: access, Data: data}
}

func fwOn() *proxmoxclient.PVEFirewallOptions {
	one := proxmoxclient.FlexInt(1)
	return &proxmoxclient.PVEFirewallOptions{Enable: &one}
}

// guestBehindFirewall: lxc 100 on pve1, firewall on, default DROP, SSH open to the world.
func guestBehindFirewall(t *testing.T) *fakeFWRepo {
	t.Helper()
	return &fakeFWRepo{
		refs: []database.GuestFirewallRef{{HostID: "h1", ConnectionID: "c1", NodeName: "pve1", GuestType: "lxc", VMID: 100}},
		snaps: []database.PVEFirewallSnapshot{
			fwSnap(t, "cluster", "", "ok", pvefirewall.Snapshot{Options: fwOn()}),
			fwSnap(t, "lxc", "pve1/100", "ok", pvefirewall.Snapshot{
				Options: fwOn(), NICs: map[string]bool{"net0": true},
				Rules: []proxmoxclient.PVEFirewallRule{{Type: "in", Action: "ACCEPT", Enable: 1, Proto: "tcp", Dport: "22"}},
			}),
		},
	}
}

func TestPVEFirewallResolver_EvaluatesTheGuestChain(t *testing.T) {
	eval := NewPVEFirewallResolver(guestBehindFirewall(t)).ForHost(context.Background(), "h1")
	if eval == nil {
		t.Fatal("a linked, readable guest must be evaluable")
	}
	if got := eval("tcp", 22); got != pvefirewall.ResultAllowed {
		t.Errorf("ssh = %q, want allowed", got)
	}
	if got := eval("tcp", 5432); got != pvefirewall.ResultDenied {
		t.Errorf("postgres = %q, want denied (default DROP)", got)
	}
}

func TestPVEFirewallResolver_SaysNothingWhenUnsure(t *testing.T) {
	ctx := context.Background()
	if NewPVEFirewallResolver(guestBehindFirewall(t)).ForHost(ctx, "other-host") != nil {
		t.Error("a host with no confirmed link has no verdict")
	}
	unreadable := guestBehindFirewall(t)
	unreadable.snaps[1].AccessStatus = "forbidden"
	if NewPVEFirewallResolver(unreadable).ForHost(ctx, "h1") != nil {
		t.Error("an unreadable guest firewall must not be guessed")
	}
	missing := guestBehindFirewall(t)
	missing.snaps = missing.snaps[:1]
	if NewPVEFirewallResolver(missing).ForHost(ctx, "h1") != nil {
		t.Error("a guest never read has no verdict")
	}
	failing := guestBehindFirewall(t)
	failing.refsErr = errors.New("db down")
	if NewPVEFirewallResolver(failing).ForHost(ctx, "h1") != nil {
		t.Error("a lookup failure must degrade to no verdict")
	}
}

func TestApplyFirewall_DowngradesOnlyDeniedListeners(t *testing.T) {
	in := []database.ExposureFindingInput{
		{RuleKey: RuleSensitivePortExposed, Subject: "tcp/5432", Severity: models.ExposureSeverityHigh,
			Evidence: map[string]any{"proto": "tcp", "port": 5432}},
		{RuleKey: RuleSensitivePortExposed, Subject: "tcp/22", Severity: models.ExposureSeverityHigh,
			Evidence: map[string]any{"proto": "tcp", "port": 22}},
		{RuleKey: RuleSSHPasswordAuth, Subject: "sshd", Severity: models.ExposureSeverityMedium,
			Evidence: map[string]any{"password_authentication": true}},
	}
	applyFirewall(NewPVEFirewallResolver(guestBehindFirewall(t)).ForHost(context.Background(), "h1"), in)

	if in[0].Severity != models.ExposureSeverityMedium || in[0].Evidence["pve_firewall"] != pvefirewall.ResultDenied {
		t.Errorf("denied listener must drop one level and say why: %+v", in[0])
	}
	if in[1].Severity != models.ExposureSeverityHigh || in[1].Evidence["pve_firewall"] != pvefirewall.ResultAllowed {
		t.Errorf("allowed listener keeps its severity: %+v", in[1])
	}
	if _, ok := in[2].Evidence["pve_firewall"]; ok || in[2].Severity != models.ExposureSeverityMedium {
		t.Errorf("a finding without a port is not a firewall matter: %+v", in[2])
	}
}

func TestApplyFirewall_NilEvaluatorChangesNothing(t *testing.T) {
	in := []database.ExposureFindingInput{{Severity: models.ExposureSeverityCritical, Evidence: map[string]any{"proto": "tcp", "port": 1}}}
	applyFirewall(nil, in)
	if in[0].Severity != models.ExposureSeverityCritical || len(in[0].Evidence) != 2 {
		t.Errorf("unexpected change: %+v", in[0])
	}
}

func TestLowerSeverityFloorsAtLow(t *testing.T) {
	for in, want := range map[string]string{
		models.ExposureSeverityCritical: models.ExposureSeverityHigh,
		models.ExposureSeverityHigh:     models.ExposureSeverityMedium,
		models.ExposureSeverityMedium:   models.ExposureSeverityLow,
		models.ExposureSeverityLow:      models.ExposureSeverityLow,
	} {
		if got := lowerSeverity(in); got != want {
			t.Errorf("lowerSeverity(%s) = %s, want %s", in, got, want)
		}
	}
}

func TestEvidencePortAcceptsJSONNumbers(t *testing.T) {
	for _, v := range []any{22, int64(22), float64(22)} {
		if p, ok := evidencePort(v); !ok || p != 22 {
			t.Errorf("evidencePort(%T) = %d, %v", v, p, ok)
		}
	}
	if _, ok := evidencePort("22"); ok {
		t.Error("a string is not a port")
	}
}

func TestIngest_QualifiesFindingsWithTheFirewallVerdict(t *testing.T) {
	repo := &fakeRepo{}
	svc := NewService(repo, nil)
	svc.SetFirewallResolver(NewPVEFirewallResolver(guestBehindFirewall(t)))
	rep := &models.ExposureReport{Listeners: []models.HostListener{{Proto: "tcp", BindIP: "0.0.0.0", Port: 5432, Scope: "any"}}}
	if err := svc.Ingest(context.Background(), "h1", rep); err != nil {
		t.Fatal(err)
	}
	f := find(repo.synced, RuleSensitivePortExposed, "tcp/5432")
	if f == nil || f.Severity != models.ExposureSeverityMedium || f.Evidence["pve_firewall"] != pvefirewall.ResultDenied {
		t.Fatalf("finding not qualified: %+v", f)
	}
}
