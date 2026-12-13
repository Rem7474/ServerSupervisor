package netpolicy

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/models"
)

type fakeCompliance struct {
	hosts     []models.Host
	listeners map[string][]models.HostListener
	acks      map[string]database.NetworkPolicyAck
	failList  bool
	refs      []database.GuestFirewallRef
	snaps     map[string][]database.PVEFirewallSnapshot
	failSnaps bool
}

func (f *fakeCompliance) ListConfirmedGuestFirewallRefs(context.Context) ([]database.GuestFirewallRef, error) {
	return f.refs, nil
}
func (f *fakeCompliance) ListPVEFirewallSnapshots(_ context.Context, id string) ([]database.PVEFirewallSnapshot, error) {
	if f.failSnaps {
		return nil, errors.New("boom")
	}
	return f.snaps[id], nil
}

func (f *fakeCompliance) GetAllHosts(context.Context) ([]models.Host, error) { return f.hosts, nil }
func (f *fakeCompliance) ListHostListeners(_ context.Context, id string) ([]models.HostListener, error) {
	if f.failList {
		return nil, errors.New("boom")
	}
	return f.listeners[id], nil
}
func (f *fakeCompliance) ListNetworkPolicyAcks(context.Context) ([]database.NetworkPolicyAck, error) {
	out := []database.NetworkPolicyAck{}
	for _, a := range f.acks {
		out = append(out, a)
	}
	return out, nil
}
func (f *fakeCompliance) SetNetworkPolicyAck(_ context.Context, a database.NetworkPolicyAck) error {
	f.acks[a.Code+"|"+a.Subject] = a
	return nil
}
func (f *fakeCompliance) DeleteNetworkPolicyAck(_ context.Context, code, subject string) (bool, error) {
	_, ok := f.acks[code+"|"+subject]
	delete(f.acks, code+"|"+subject)
	return ok, nil
}

func tcp(port int, scope string) models.HostListener {
	return models.HostListener{Proto: "tcp", Port: port, Scope: scope, BindIP: "0.0.0.0"}
}

func complianceSetup() (*Service, *fakeRepo, *fakeCompliance) {
	repo := newFake()
	repo.zones["apps"].Members = []database.NetworkZoneMember{{Kind: "cidr", Ref: "10.0.0.0/24"}}
	src := &fakeCompliance{
		hosts: []models.Host{
			{ID: "h1", Name: "wiki", IPAddress: "10.0.0.20"},
			{ID: "h2", Name: "stray", IPAddress: "192.168.77.9"},
			{ID: "h3", Name: "noip"},
		},
		listeners: map[string][]models.HostListener{"h1": {tcp(8080, "any"), tcp(5432, "any"), tcp(9000, "loopback")}},
		acks:      map[string]database.NetworkPolicyAck{},
	}
	svc := NewService(repo)
	svc.now = func() time.Time { return time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC) }
	svc.EnableCompliance(src)
	return svc, repo, src
}

func codes(fs []Finding) map[string]Finding {
	m := map[string]Finding{}
	for _, f := range fs {
		m[f.Code+"|"+f.Subject] = f
	}
	return m
}

func TestComplianceFlagsHostsAndListenersOutsidePolicy(t *testing.T) {
	svc, _, _ := complianceSetup()
	rep, err := svc.Compliance(context.Background())
	if err != nil || !rep.Configured {
		t.Fatalf("err=%v configured=%v", err, rep.Configured)
	}
	got := codes(rep.Findings)
	// loopback is ignored, a host without an address is not placed, the stray host has no zone.
	for _, want := range []string{"host_without_zone|h2", "listener_not_in_policy|h1:tcp/8080", "listener_not_in_policy|h1:tcp/5432"} {
		if _, ok := got[want]; !ok {
			t.Errorf("missing %s in %v", want, got)
		}
	}
	if len(rep.Findings) != 3 || rep.Open != 3 {
		t.Fatalf("findings=%d open=%d", len(rep.Findings), rep.Open)
	}
	// A sensitive port ranks first.
	if rep.Findings[0].Subject != "h1:tcp/5432" || rep.Findings[0].Severity != SeverityHigh {
		t.Fatalf("first = %+v", rep.Findings[0])
	}
}

func TestComplianceFlowCoverage(t *testing.T) {
	_, _, src := complianceSetup()
	zones := []database.NetworkZone{{Key: "apps", Members: []database.NetworkZoneMember{{Kind: "cidr", Ref: "10.0.0.0/24"}}}}
	now := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	past, future := now.Add(-time.Hour), now.Add(time.Hour)
	flow := func(mut func(*database.NetworkFlowRule)) []database.NetworkFlowRule {
		f := database.NetworkFlowRule{DstKind: "zone", DstRef: "apps", Proto: "tcp", Ports: "8000:8100", Enabled: true, Status: "active"}
		mut(&f)
		return []database.NetworkFlowRule{f}
	}
	open := func(flows []database.NetworkFlowRule) bool {
		fs := EvaluateCompliance(zones, flows, src.hosts[:1], map[string][]models.HostListener{"h1": {tcp(8080, "any")}}, nil, now)
		return len(fs) == 1
	}
	cases := []struct {
		name     string
		flows    []database.NetworkFlowRule
		wantOpen bool
	}{
		{"zone range covers", flow(func(*database.NetworkFlowRule) {}), false},
		{"host target covers", flow(func(f *database.NetworkFlowRule) { f.DstKind, f.DstRef = "host", "h1" }), false},
		{"ip target covers", flow(func(f *database.NetworkFlowRule) { f.DstKind, f.DstRef = "ip", "10.0.0.20" }), false},
		{"cidr target covers", flow(func(f *database.NetworkFlowRule) { f.DstKind, f.DstRef = "cidr", "10.0.0.0/16" }), false},
		{"any proto covers", flow(func(f *database.NetworkFlowRule) { f.Proto, f.Ports = "any", "" }), false},
		{"unexpired covers", flow(func(f *database.NetworkFlowRule) { f.ExpiresAt = &future }), false},
		{"expired does not", flow(func(f *database.NetworkFlowRule) { f.ExpiresAt = &past }), true},
		{"disabled does not", flow(func(f *database.NetworkFlowRule) { f.Enabled = false }), true},
		{"pending does not", flow(func(f *database.NetworkFlowRule) { f.Status = "pending" }), true},
		{"other port does not", flow(func(f *database.NetworkFlowRule) { f.Ports = "80,443" }), true},
		{"udp flow does not cover tcp", flow(func(f *database.NetworkFlowRule) { f.Proto = "udp" }), true},
		{"other zone does not", flow(func(f *database.NetworkFlowRule) { f.DstRef = "admin" }), true},
		{"other host does not", flow(func(f *database.NetworkFlowRule) { f.DstKind, f.DstRef = "host", "h9" }), true},
		{"other ip does not", flow(func(f *database.NetworkFlowRule) { f.DstKind, f.DstRef = "ip", "10.0.0.21" }), true},
		{"other cidr does not", flow(func(f *database.NetworkFlowRule) { f.DstKind, f.DstRef = "cidr", "10.9.0.0/16" }), true},
		{"unparsable cidr does not", flow(func(f *database.NetworkFlowRule) { f.DstKind, f.DstRef = "cidr", "nope" }), true},
		{"unparsable ip does not", flow(func(f *database.NetworkFlowRule) { f.DstKind, f.DstRef = "ip", "nope" }), true},
		{"unknown kind does not", flow(func(f *database.NetworkFlowRule) { f.DstKind = "weird" }), true},
		{"malformed ports do not", flow(func(f *database.NetworkFlowRule) { f.Ports = "x,1:y" }), true},
		{"no flow at all", nil, true},
	}
	for _, c := range cases {
		if got := open(c.flows); got != c.wantOpen {
			t.Errorf("%s: finding=%v, want %v", c.name, got, c.wantOpen)
		}
	}
}

func TestComplianceDedupesDualStackListeners(t *testing.T) {
	zones := []database.NetworkZone{{Key: "apps", Members: []database.NetworkZoneMember{{Kind: "cidr", Ref: "10.0.0.0/24"}}}}
	hosts := []models.Host{{ID: "h1", Name: "wiki", IPAddress: "10.0.0.20"}}
	ls := map[string][]models.HostListener{"h1": {tcp(80, "any"), {Proto: "tcp", Port: 80, Scope: "any", BindIP: "::"}}}
	if fs := EvaluateCompliance(zones, nil, hosts, ls, nil, time.Now()); len(fs) != 1 {
		t.Fatalf("findings = %d, want 1", len(fs))
	}
}

func TestComplianceNeedsAPolicyFirst(t *testing.T) {
	svc, repo, _ := complianceSetup()
	repo.zones["apps"].Members = nil
	rep, err := svc.Compliance(context.Background())
	if err != nil || rep.Configured || len(rep.Findings) != 0 || rep.Open != 0 {
		t.Fatalf("rep=%+v err=%v", rep, err)
	}
}

func TestComplianceAckLifecycle(t *testing.T) {
	ctx := context.Background()
	svc, _, _ := complianceSetup()
	a := Actor{Username: "admin"}
	if err := svc.AckFinding(ctx, a, FindingHostWithoutZone, "h2", "  "); status(err) != 400 {
		t.Fatalf("blank reason = %v", err)
	}
	if err := svc.AckFinding(ctx, a, "bogus", "h2", "why"); status(err) != 400 {
		t.Fatalf("bad code = %v", err)
	}
	if err := svc.AckFinding(ctx, a, FindingHostWithoutZone, " ", "why"); status(err) != 400 {
		t.Fatalf("blank subject = %v", err)
	}
	if err := svc.AckFinding(ctx, a, FindingHostWithoutZone, "h2", "invité"); err != nil {
		t.Fatal(err)
	}
	rep, _ := svc.Compliance(ctx)
	f := codes(rep.Findings)["host_without_zone|h2"]
	if f.Ack == nil || f.Ack.Reason != "invité" || rep.Open != 2 {
		t.Fatalf("ack=%+v open=%d", f.Ack, rep.Open)
	}
	if err := svc.UnackFinding(ctx, a, FindingHostWithoutZone, "h2"); err != nil {
		t.Fatal(err)
	}
	if err := svc.UnackFinding(ctx, a, FindingHostWithoutZone, "h2"); status(err) != 404 {
		t.Fatalf("second unack = %v", err)
	}
	if rep, _ = svc.Compliance(ctx); rep.Open != 3 {
		t.Fatalf("open after unack = %d", rep.Open)
	}
}

func TestComplianceNotConfiguredAndRepoFailure(t *testing.T) {
	ctx := context.Background()
	bare := NewService(newFake())
	if _, err := bare.Compliance(ctx); err == nil {
		t.Fatal("compliance without a source must fail")
	}
	if err := bare.AckFinding(ctx, Actor{}, FindingHostWithoutZone, "h", "r"); err == nil {
		t.Fatal("ack without a source must fail")
	}
	if err := bare.UnackFinding(ctx, Actor{}, FindingHostWithoutZone, "h"); err == nil {
		t.Fatal("unack without a source must fail")
	}
	svc, _, src := complianceSetup()
	src.failList = true
	if _, err := svc.Compliance(ctx); status(err) != 500 {
		t.Fatalf("listener failure = %v", err)
	}
}
