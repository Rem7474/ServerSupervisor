package netpolicy

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/serversupervisor/server/internal/apperr"
	"github.com/serversupervisor/server/internal/database"
)

type fakeRepo struct {
	zones  map[string]*database.NetworkZone
	flows  map[string]*database.NetworkFlowRule
	audits []string
	seq    int
	failOn string
}

func newFake() *fakeRepo {
	r := &fakeRepo{zones: map[string]*database.NetworkZone{}, flows: map[string]*database.NetworkFlowRule{}}
	for _, k := range []string{"admin", "dmz", "apps", "iot", "sandbox", "external"} {
		r.zones[k] = &database.NetworkZone{ID: "z-" + k, Key: k, Label: k}
	}
	return r
}

func (f *fakeRepo) id(p string) string { f.seq++; return p + string(rune('a'+f.seq)) }

func (f *fakeRepo) ListNetworkZones(context.Context) ([]database.NetworkZone, error) {
	out := []database.NetworkZone{}
	for _, z := range f.zones {
		out = append(out, *z)
	}
	return out, nil
}
func (f *fakeRepo) GetNetworkZoneByKey(_ context.Context, k string) (*database.NetworkZone, error) {
	return f.zones[k], nil
}
func (f *fakeRepo) CreateNetworkZone(_ context.Context, z database.NetworkZone) (string, error) {
	z.ID = f.id("z")
	f.zones[z.Key] = &z
	return z.ID, nil
}
func (f *fakeRepo) UpdateNetworkZone(_ context.Context, z database.NetworkZone) (bool, error) {
	f.zones[z.Key] = &z
	return true, nil
}
func (f *fakeRepo) CountFlowRulesForZoneKey(_ context.Context, key string) (int, error) {
	n := 0
	for _, fl := range f.flows {
		if (fl.SrcKind == "zone" && fl.SrcRef == key) || (fl.DstKind == "zone" && fl.DstRef == key) {
			n++
		}
	}
	return n, nil
}
func (f *fakeRepo) DeleteNetworkZone(_ context.Context, id string) (bool, error) {
	for k, z := range f.zones {
		if z.ID == id {
			delete(f.zones, k)
		}
	}
	return true, nil
}
func (f *fakeRepo) AddNetworkZoneMember(_ context.Context, zoneID, kind, ref string) (string, error) {
	return "m1", nil
}
func (f *fakeRepo) DeleteNetworkZoneMember(_ context.Context, _, id string) (bool, error) {
	return id == "m1", nil
}
func (f *fakeRepo) ListNetworkFlowRules(context.Context) ([]database.NetworkFlowRule, error) {
	out := []database.NetworkFlowRule{}
	for _, fl := range f.flows {
		out = append(out, *fl)
	}
	return out, nil
}
func (f *fakeRepo) GetNetworkFlowRule(_ context.Context, id string) (*database.NetworkFlowRule, error) {
	return f.flows[id], nil
}
func (f *fakeRepo) CreateNetworkFlowRule(_ context.Context, fl database.NetworkFlowRule) (string, error) {
	if f.failOn == "create" {
		return "", errors.New("db down")
	}
	fl.ID = f.id("f")
	f.flows[fl.ID] = &fl
	return fl.ID, nil
}
func (f *fakeRepo) UpdateNetworkFlowRule(_ context.Context, fl database.NetworkFlowRule) (bool, error) {
	f.flows[fl.ID] = &fl
	return true, nil
}
func (f *fakeRepo) DeleteNetworkFlowRule(_ context.Context, id string) (bool, error) {
	delete(f.flows, id)
	return true, nil
}
func (f *fakeRepo) CreateAuditLog(_ context.Context, _, action, _, _, _, status string) (int64, error) {
	f.audits = append(f.audits, action+":"+status)
	return 1, nil
}

var admin = Actor{Username: "root", ClientIP: "10.0.0.1"}

func status(err error) int {
	var e *apperr.Error
	if errors.As(err, &e) {
		return e.HTTPStatus
	}
	return 0
}

func okFlow() FlowInput {
	return FlowInput{SrcKind: "zone", SrcRef: "dmz", DstKind: "zone", DstRef: "apps", Proto: "tcp", Ports: "8080", Reason: "reverse proxy"}
}

func TestCreateFlowValidation(t *testing.T) {
	cases := map[string]func(*FlowInput){
		"no reason":          func(f *FlowInput) { f.Reason = "  " },
		"bad src kind":       func(f *FlowInput) { f.SrcKind = "galaxy" },
		"unknown zone":       func(f *FlowInput) { f.DstRef = "nowhere" },
		"bad proto":          func(f *FlowInput) { f.Proto = "sctp" },
		"tcp without ports":  func(f *FlowInput) { f.Ports = "" },
		"port out of range":  func(f *FlowInput) { f.Ports = "70000" },
		"reversed range":     func(f *FlowInput) { f.Ports = "90:80" },
		"non numeric port":   func(f *FlowInput) { f.Ports = "http" },
		"icmp with ports":    func(f *FlowInput) { f.Proto = "icmp" },
		"bad cidr":           func(f *FlowInput) { f.SrcKind, f.SrcRef = "cidr", "10.0.0.1/99" },
		"bad ip":             func(f *FlowInput) { f.SrcKind, f.SrcRef = "ip", "999.1.1.1" },
		"host not an id":     func(f *FlowInput) { f.SrcKind, f.SrcRef = "host", "my-host" },
		"npm origin by hand": func(f *FlowInput) { f.Origin = "npm" },
		"expired":            func(f *FlowInput) { p := time.Now().Add(-time.Hour); f.ExpiresAt = &p },
	}
	for name, mutate := range cases {
		repo := newFake()
		in := okFlow()
		mutate(&in)
		if _, err := NewService(repo).CreateFlow(context.Background(), admin, in); status(err) != 400 {
			t.Errorf("%s: want 400, got %v", name, err)
		}
		if len(repo.flows) != 0 {
			t.Errorf("%s: invalid flow was stored", name)
		}
	}
}

func TestCreateFlowOK(t *testing.T) {
	repo := newFake()
	svc := NewService(repo)
	in := okFlow()
	in.Ports = " 80, 443 "
	f, err := svc.CreateFlow(context.Background(), admin, in)
	if err != nil {
		t.Fatal(err)
	}
	if f.Ports != "80,443" || f.Origin != "manual" || f.Status != "active" || !f.Enabled || f.CreatedBy != "root" {
		t.Fatalf("got %+v", f)
	}
	// ICMP needs no ports and addresses are accepted.
	icmp := FlowInput{SrcKind: "ip", SrcRef: "192.168.1.10", DstKind: "cidr", DstRef: "192.168.1.0/24", Proto: "icmp", Reason: "ping"}
	if _, err := svc.CreateFlow(context.Background(), admin, icmp); err != nil {
		t.Fatal(err)
	}
	if len(repo.audits) != 2 || repo.audits[0] != "network_policy_flow_create:success" {
		t.Fatalf("audits %v", repo.audits)
	}
}

func TestCreateFlowDBFailureIsAudited(t *testing.T) {
	repo := newFake()
	repo.failOn = "create"
	if _, err := NewService(repo).CreateFlow(context.Background(), admin, okFlow()); status(err) != 500 {
		t.Fatalf("got %v", err)
	}
	if len(repo.audits) != 1 || repo.audits[0] != "network_policy_flow_create:failed" {
		t.Fatalf("audits %v", repo.audits)
	}
}

func TestUpdateFlowKeepsOriginAndStatus(t *testing.T) {
	repo := newFake()
	repo.flows["f1"] = &database.NetworkFlowRule{ID: "f1", Origin: "npm", Status: "pending"}
	in := okFlow()
	in.Origin = "manual" // must not rewrite the origin
	f, err := NewService(repo).UpdateFlow(context.Background(), admin, "f1", in)
	if err != nil || f.Origin != "npm" || f.Status != "pending" || f.DstRef != "apps" {
		t.Fatalf("f=%+v err=%v", f, err)
	}
	if _, err := NewService(repo).UpdateFlow(context.Background(), admin, "missing", okFlow()); status(err) != 404 {
		t.Fatalf("want 404, got %v", err)
	}
}

func TestApproveFlow(t *testing.T) {
	repo := newFake()
	repo.flows["p"] = &database.NetworkFlowRule{ID: "p", Status: "pending", Enabled: false}
	repo.flows["a"] = &database.NetworkFlowRule{ID: "a", Status: "active", Enabled: true}
	svc := NewService(repo)
	f, err := svc.ApproveFlow(context.Background(), admin, "p")
	if err != nil || f.Status != "active" || !f.Enabled {
		t.Fatalf("f=%+v err=%v", f, err)
	}
	if _, err := svc.ApproveFlow(context.Background(), admin, "a"); status(err) != 409 {
		t.Fatalf("approving an active flow: %v", err)
	}
	if _, err := svc.ApproveFlow(context.Background(), admin, "zz"); status(err) != 404 {
		t.Fatalf("missing: %v", err)
	}
}

func TestZoneLifecycle(t *testing.T) {
	repo := newFake()
	svc := NewService(repo)
	ctx := context.Background()

	for name, in := range map[string]ZoneInput{
		"bad key":   {Key: "Bad Key", Label: "x"},
		"no label":  {Key: "lab", Label: " "},
		"bad color": {Key: "lab", Label: "Lab", Color: "red"},
	} {
		if _, err := svc.CreateZone(ctx, admin, in); status(err) != 400 {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := svc.CreateZone(ctx, admin, ZoneInput{Key: "apps", Label: "dup"}); status(err) != 409 {
		t.Fatalf("duplicate key: %v", err)
	}
	z, err := svc.CreateZone(ctx, admin, ZoneInput{Key: "lab", Label: "Lab"})
	if err != nil || z.Color != "#6c757d" {
		t.Fatalf("z=%+v err=%v", z, err)
	}

	// The key is immutable on update.
	u, err := svc.UpdateZone(ctx, admin, "lab", ZoneInput{Key: "other", Label: "Labo", Color: "#112233", NPMAllowed: true})
	if err != nil || u.Key != "lab" || !u.NPMAllowed {
		t.Fatalf("u=%+v err=%v", u, err)
	}
	if _, err := svc.UpdateZone(ctx, admin, "ghost", ZoneInput{Label: "x"}); status(err) != 404 {
		t.Fatalf("got %v", err)
	}

	// A zone named by a flow cannot be deleted.
	repo.flows["f"] = &database.NetworkFlowRule{ID: "f", SrcKind: "zone", SrcRef: "lab"}
	if err := svc.DeleteZone(ctx, admin, "lab"); status(err) != 409 {
		t.Fatalf("zone in use: %v", err)
	}
	delete(repo.flows, "f")
	if err := svc.DeleteZone(ctx, admin, "lab"); err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteZone(ctx, admin, "lab"); status(err) != 404 {
		t.Fatalf("already gone: %v", err)
	}
}

func TestMembers(t *testing.T) {
	svc := NewService(newFake())
	ctx := context.Background()
	if _, err := svc.AddMember(ctx, admin, "apps", MemberInput{Kind: "ip", Ref: "192.168.1.5"}); err != nil {
		t.Fatal(err)
	}
	for name, in := range map[string]MemberInput{
		"zone in zone": {Kind: "zone", Ref: "dmz"},
		"bad ip":       {Kind: "ip", Ref: "nope"},
		"bad kind":     {Kind: "x", Ref: "y"},
	} {
		if _, err := svc.AddMember(ctx, admin, "apps", in); status(err) != 400 {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := svc.AddMember(ctx, admin, "ghost", MemberInput{Kind: "ip", Ref: "1.1.1.1"}); status(err) != 404 {
		t.Fatalf("unknown zone: %v", err)
	}
	if err := svc.RemoveMember(ctx, admin, "apps", "m1"); err != nil {
		t.Fatal(err)
	}
	if err := svc.RemoveMember(ctx, admin, "apps", "nope"); status(err) != 404 {
		t.Fatalf("unknown member: %v", err)
	}
	if err := svc.RemoveMember(ctx, admin, "ghost", "m1"); status(err) != 404 {
		t.Fatalf("unknown zone: %v", err)
	}
}

func TestSeedProposalsAreAllValidAndImportIsIdempotent(t *testing.T) {
	repo := newFake()
	svc := NewService(repo)
	ctx := context.Background()
	var keys []string
	for _, p := range svc.SeedProposals() {
		keys = append(keys, p.Key)
		if _, err := svc.buildFlow(ctx, p.FlowInput); err != nil {
			t.Fatalf("seed %s is invalid: %v", p.Key, err)
		}
	}
	// Proposals only list; nothing is stored until imported.
	if len(repo.flows) != 0 {
		t.Fatal("listing the seed stored flows")
	}
	got, err := svc.ImportSeed(ctx, admin, keys)
	if err != nil || len(got) != len(keys) {
		t.Fatalf("import: %d of %d err=%v", len(got), len(keys), err)
	}
	for _, f := range got {
		if f.Origin != "imported" {
			t.Fatalf("origin %q", f.Origin)
		}
	}
	again, err := svc.ImportSeed(ctx, admin, keys)
	if err != nil || len(again) != 0 || len(repo.flows) != len(keys) {
		t.Fatalf("second import must add nothing: %d flows=%d err=%v", len(again), len(repo.flows), err)
	}
	if _, err := svc.ImportSeed(ctx, admin, nil); status(err) != 400 {
		t.Fatalf("empty selection: %v", err)
	}
	if _, err := svc.ImportSeed(ctx, admin, []string{"nope"}); status(err) != 400 {
		t.Fatalf("unknown key: %v", err)
	}
}

func TestOverviewAndDeleteFlow(t *testing.T) {
	repo := newFake()
	repo.flows["f"] = &database.NetworkFlowRule{ID: "f"}
	svc := NewService(repo)
	o, err := svc.Overview(context.Background())
	if err != nil || len(o.Zones) != 6 || len(o.Flows) != 1 {
		t.Fatalf("o=%+v err=%v", o, err)
	}
	if err := svc.DeleteFlow(context.Background(), admin, "f"); err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteFlow(context.Background(), admin, "f"); status(err) != 404 {
		t.Fatalf("got %v", err)
	}
}
