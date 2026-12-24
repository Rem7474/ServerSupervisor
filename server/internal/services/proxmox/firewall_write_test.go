package proxmox

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/serversupervisor/server/internal/apperr"
	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/models"
	"github.com/serversupervisor/server/internal/proxmoxclient"
	"github.com/serversupervisor/server/internal/pvefirewall"
	"github.com/serversupervisor/server/internal/testutil"
)

func TestPortCovered(t *testing.T) {
	cases := []struct {
		list string
		port int
		want bool
	}{
		{"22", 22, true}, {"80,443", 22, false}, {"8000:9000", 8006, true},
		{"1:1023", 22, true}, {"ssh", 22, false}, {"", 22, false}, {"80,22", 22, true}, {"100:abc", 22, false},
	}
	for _, c := range cases {
		if got := portCovered(c.list, c.port); got != c.want {
			t.Errorf("portCovered(%q,%d) = %v, want %v", c.list, c.port, got, c.want)
		}
	}
}

func TestValidateFirewallRule(t *testing.T) {
	ok := FirewallRuleInput{Type: "in", Action: "ACCEPT", Enable: true, Proto: "tcp", Dport: "443"}
	bad := func(mut func(*FirewallRuleInput)) FirewallRuleInput { in := ok; mut(&in); return in }
	cases := []struct {
		name    string
		kind    string
		in      FirewallRuleInput
		wantErr string
	}{
		{"valid guest rule", "qemu", ok, ""},
		{"valid ip, cidr and alias sources", "lxc", bad(func(i *FirewallRuleInput) { i.Source = "10.0.0.0/24,+trusted,dc/office" }), ""},
		{"bad type", "qemu", bad(func(i *FirewallRuleInput) { i.Type = "forward" }), "type"},
		{"bad action", "qemu", bad(func(i *FirewallRuleInput) { i.Action = "ALLOW" }), "action"},
		{"source with a space", "qemu", bad(func(i *FirewallRuleInput) { i.Source = "1.1.1.1 ; rm" }), "source"},
		{"port with a symbol", "qemu", bad(func(i *FirewallRuleInput) { i.Dport = "80;" }), "dport"},
		{"ports without tcp/udp", "qemu", bad(func(i *FirewallRuleInput) { i.Proto = "icmp" }), "ports"},
		{"macro together with ports", "qemu", bad(func(i *FirewallRuleInput) { i.Macro = "HTTPS" }), "macro"},
		{"bad iface", "qemu", bad(func(i *FirewallRuleInput) { i.Iface = "eth0" }), "iface"},
		{"iface on cluster", "cluster", bad(func(i *FirewallRuleInput) { i.Iface = "net0" }), "guest"},
		{"bad log level", "qemu", bad(func(i *FirewallRuleInput) { i.Log = "loud" }), "log"},
		{"multi-line comment", "qemu", bad(func(i *FirewallRuleInput) { i.Comment = "a\nb" }), "comment"},
		{"drop everything at cluster", "cluster", FirewallRuleInput{Type: "in", Action: "DROP", Enable: true}, "all inbound"},
		{"drop 8006 from anywhere on a node", "node", FirewallRuleInput{Type: "in", Action: "REJECT", Enable: true, Proto: "tcp", Dport: "8000:9000"}, "web interface"},
		{"drop ssh macro from anywhere", "cluster", FirewallRuleInput{Type: "in", Action: "DROP", Enable: true, Macro: "SSH"}, "SSH"},
		{"drop 22 from a restricted source is allowed", "node", FirewallRuleInput{Type: "in", Action: "DROP", Enable: true, Proto: "tcp", Dport: "22", Source: "203.0.113.0/24"}, ""},
		{"disabled lockout rule is allowed", "cluster", FirewallRuleInput{Type: "in", Action: "DROP", Enable: false}, ""},
		{"guest drop-all is allowed", "qemu", FirewallRuleInput{Type: "in", Action: "DROP", Enable: true}, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			spec, err := validateFirewallRule(c.kind, c.in)
			if c.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if spec.Type != c.in.Type || spec.Action != c.in.Action {
					t.Fatalf("spec = %+v", spec)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), c.wantErr) {
				t.Fatalf("error = %v, want one mentioning %q", err, c.wantErr)
			}
		})
	}
}

func TestParseFirewallScope(t *testing.T) {
	if s, err := parseFirewallScope("qemu", "pve/101"); err != nil || s.Node != "pve" || s.VMID != 101 {
		t.Fatalf("qemu: %+v %v", s, err)
	}
	if s, err := parseFirewallScope("node", "pve"); err != nil || s.Node != "pve" {
		t.Fatalf("node: %+v %v", s, err)
	}
	if _, err := parseFirewallScope("cluster", ""); err != nil {
		t.Fatal(err)
	}
	for _, c := range [][2]string{{"lxc", "pve"}, {"lxc", "pve/x"}, {"lxc", "pve/0"}, {"vm", "pve/1"}} {
		if _, err := parseFirewallScope(c[0], c[1]); err == nil {
			t.Errorf("%v must be refused", c)
		}
	}
}

// fakeRuleServer is a PVE that serves the firewall reads of lxc pve/101 and
// applies rule writes the way pve-firewall does: a new rule goes to the top,
// `moveto` inserts before an index of the current list and ignores the rest.
type fakeRuleServer struct {
	mu     sync.Mutex
	writes []string
	forms  []url.Values
	rules  []map[string]any
	status int
}

func (f *fakeRuleServer) list() []map[string]any {
	out := []map[string]any{}
	for i, r := range f.rules {
		c := map[string]any{"pos": i, "digest": "abc"}
		for k, v := range r {
			if k != "pos" && k != "digest" {
				c[k] = v
			}
		}
		out = append(out, c)
	}
	return out
}

func (f *fakeRuleServer) dports() string {
	out := []string{}
	for _, r := range f.rules {
		s := fmt.Sprint(r["dport"])
		if r["enable"] == 0 {
			s += "(off)"
		}
		out = append(out, s)
	}
	return strings.Join(out, " ")
}

func ruleFrom(form url.Values) map[string]any {
	enable := 0
	if form.Get("enable") == "1" {
		enable = 1
	}
	return map[string]any{"type": form.Get("type"), "action": form.Get("action"), "enable": enable, "dport": form.Get("dport"), "proto": form.Get("proto")}
}

func (f *fakeRuleServer) handler() http.Handler {
	mux := http.NewServeMux()
	const base = "/nodes/pve/lxc/101"
	data := func(w http.ResponseWriter, v any) {
		b, _ := json.Marshal(map[string]any{"data": v})
		_, _ = w.Write(b)
	}
	mux.HandleFunc(base+"/firewall/options", func(w http.ResponseWriter, _ *http.Request) { data(w, map[string]any{"enable": 1}) })
	mux.HandleFunc(base+"/firewall/ipset", func(w http.ResponseWriter, _ *http.Request) { data(w, []any{}) })
	mux.HandleFunc(base+"/firewall/aliases", func(w http.ResponseWriter, _ *http.Request) { data(w, []any{}) })
	mux.HandleFunc(base+"/config", func(w http.ResponseWriter, _ *http.Request) { data(w, map[string]any{"net0": "name=eth0,firewall=1"}) })
	mux.HandleFunc(base+"/firewall/rules", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		if r.Method == http.MethodPost {
			if f.status != 0 {
				w.WriteHeader(f.status)
				return
			}
			body, _ := io.ReadAll(r.Body)
			form, _ := url.ParseQuery(string(body))
			f.writes, f.forms = append(f.writes, "POST "+r.URL.Path), append(f.forms, form)
			f.rules = append([]map[string]any{ruleFrom(form)}, f.rules...)
			data(w, nil)
			return
		}
		data(w, f.list())
	})
	mux.HandleFunc(base+"/firewall/rules/", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.writes = append(f.writes, r.Method+" "+r.URL.Path+"?"+r.URL.RawQuery)
		pos, err := strconv.Atoi(r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:])
		if err != nil || pos >= len(f.rules) {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		if r.Method == http.MethodDelete {
			f.rules = append(f.rules[:pos:pos], f.rules[pos+1:]...)
			data(w, nil)
			return
		}
		body, _ := io.ReadAll(r.Body)
		form, _ := url.ParseQuery(string(body))
		f.forms = append(f.forms, form)
		if form.Has("moveto") {
			to, _ := strconv.Atoi(form.Get("moveto"))
			out := []map[string]any{}
			for i, rule := range f.rules {
				if i == pos {
					continue
				}
				if i == to {
					out = append(out, f.rules[pos])
				}
				out = append(out, rule)
			}
			if to >= len(f.rules) {
				out = append(out, f.rules[pos])
			}
			f.rules = out
		} else {
			f.rules[pos] = ruleFrom(form)
		}
		data(w, nil)
	})
	return mux
}

func firewallWriteFixture(t *testing.T, f *fakeRuleServer) (*Service, FirewallTarget, *database.DB) {
	t.Helper()
	db := testutil.NewPostgresDB(t)
	ctx := context.Background()
	srv := httptest.NewServer(f.handler())
	t.Cleanup(srv.Close)
	connID, err := db.CreateProxmoxConnection(ctx, models.ProxmoxConnectionRequest{
		Name: "fw", APIURL: srv.URL, TokenID: "r@pam!t", TokenSecret: "s", Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	snap := pvefirewall.Snapshot{Options: &proxmoxclient.PVEFirewallOptions{}}
	data, _ := json.Marshal(snap)
	if err := db.SavePVEFirewallSnapshot(ctx, database.PVEFirewallSnapshot{
		ConnectionID: connID, ScopeKind: "lxc", ScopeRef: "pve/101", Data: data, Hash: "h0",
	}, nil); err != nil {
		t.Fatal(err)
	}
	return NewService(db, nil, nil), FirewallTarget{ConnectionID: connID, Kind: "lxc", Ref: "pve/101"}, db
}

func connURL(t *testing.T, db *database.DB, tgt FirewallTarget) string {
	t.Helper()
	c, err := db.GetProxmoxConnectionByID(context.Background(), tgt.ConnectionID)
	if err != nil || c == nil {
		t.Fatal(err)
	}
	return c.APIURL
}

func auditStatus(t *testing.T, db *database.DB, action string) []string {
	t.Helper()
	rows, err := db.Query(context.Background(), `SELECT status FROM audit_logs WHERE action = $1 ORDER BY id`, action)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var s string
		_ = rows.Scan(&s)
		out = append(out, s)
	}
	return out
}

func TestFirewallRuleWritesReachPVEAuditAndRefreshSnapshot(t *testing.T) {
	f := &fakeRuleServer{}
	svc, tgt, db := firewallWriteFixture(t, f)
	ctx := context.Background()
	actor := Actor{Username: "admin", ClientIP: "10.0.0.1"}

	// An insertion at a position needs the revision of what is there now.
	live, err := collectFirewall(proxmoxclient.New(connURL(t, db, tgt), "r@pam!t", "s", false), proxmoxclient.FirewallScope{Kind: proxmoxclient.FirewallLXC, Node: "pve", VMID: 101})
	if err != nil {
		t.Fatal(err)
	}
	pos := 0
	in := FirewallRuleInput{Type: "in", Action: "ACCEPT", Enable: true, Proto: "tcp", Dport: "443", Pos: &pos, Revision: live.Hash()}
	if err := svc.FirewallRuleCreate(ctx, tgt, in, actor); err != nil {
		t.Fatal(err)
	}
	if len(f.writes) != 1 || f.forms[0].Get("dport") != "443" {
		t.Fatalf("PVE did not receive the rule: %v %v", f.writes, f.forms)
	}
	// The stored scope was re-read: it now holds the new rule without waiting for a poll.
	snap, err := db.GetPVEFirewallSnapshot(ctx, tgt.ConnectionID, "lxc", "pve/101")
	if err != nil || snap == nil {
		t.Fatal(err)
	}
	var stored pvefirewall.Snapshot
	if err := json.Unmarshal(snap.Data, &stored); err != nil || len(stored.Rules) != 1 || stored.Rules[0].Dport != "443" {
		t.Fatalf("stored snapshot = %+v (%v)", stored, err)
	}
	if ch, _ := db.ListPVEFirewallChanges(ctx, tgt.ConnectionID, 0); len(ch) != 1 {
		t.Fatalf("the write must be recorded in the change history, got %d", len(ch))
	}

	up := FirewallRuleInput{Type: "in", Action: "DROP", Enable: true, Proto: "tcp", Dport: "23", Revision: snap.Hash}
	if err := svc.FirewallRuleUpdate(ctx, tgt, 0, up, actor); err != nil {
		t.Fatal(err)
	}
	if snap, err = db.GetPVEFirewallSnapshot(ctx, tgt.ConnectionID, "lxc", "pve/101"); err != nil {
		t.Fatal(err)
	}
	if err := svc.FirewallRuleDelete(ctx, tgt, 0, snap.Hash, actor); err != nil {
		t.Fatal(err)
	}
	if got := f.writes[len(f.writes)-1]; !strings.HasPrefix(got, "DELETE ") || !strings.Contains(got, "digest=abc") {
		t.Fatalf("delete request = %q", got)
	}
	for _, a := range []string{"proxmox_firewall_rule_create", "proxmox_firewall_rule_update", "proxmox_firewall_rule_delete"} {
		if st := auditStatus(t, db, a); len(st) != 1 || st[0] != "success" {
			t.Errorf("%s audit = %v, want one success", a, st)
		}
	}
}

func TestFirewallRuleWriteFailureIsAuditedAndClassified(t *testing.T) {
	f := &fakeRuleServer{status: http.StatusForbidden}
	svc, tgt, db := firewallWriteFixture(t, f)
	err := svc.FirewallRuleCreate(context.Background(), tgt, FirewallRuleInput{Type: "in", Action: "ACCEPT", Enable: true}, Actor{Username: "admin"})
	if e, ok := err.(*apperr.Error); !ok || e.HTTPStatus != http.StatusForbidden {
		t.Fatalf("a PVE 403 must surface as Forbidden, got %v", err)
	}
	if st := auditStatus(t, db, "proxmox_firewall_rule_create"); len(st) != 1 || st[0] != "failed" {
		t.Fatalf("audit = %v, want one failed", st)
	}
}

func TestFirewallRuleWriteRefusesUnknownScopeAndInvalidRule(t *testing.T) {
	f := &fakeRuleServer{}
	svc, tgt, db := firewallWriteFixture(t, f)
	ctx := context.Background()

	other := tgt
	other.Ref = "pve/999"
	if err := svc.FirewallRuleCreate(ctx, other, FirewallRuleInput{Type: "in", Action: "ACCEPT"}, Actor{}); err == nil {
		t.Fatal("a scope the poller does not know must be refused")
	}
	if err := svc.FirewallRuleCreate(ctx, tgt, FirewallRuleInput{Type: "in", Action: "NOPE"}, Actor{}); err == nil {
		t.Fatal("an invalid rule must be refused")
	}
	if err := svc.FirewallRuleUpdate(ctx, tgt, -1, FirewallRuleInput{Type: "in", Action: "ACCEPT"}, Actor{}); err == nil {
		t.Fatal("a negative position must be refused")
	}
	if err := svc.FirewallRuleDelete(ctx, tgt, -1, "", Actor{}); err == nil {
		t.Fatal("a negative position must be refused")
	}
	if len(f.writes) != 0 {
		t.Fatalf("nothing may reach PVE for a refused write: %v", f.writes)
	}
	if st := auditStatus(t, db, "proxmox_firewall_rule_create"); len(st) != 0 {
		t.Fatalf("a refused write is not audited as an action: %v", st)
	}
}

// Positions shift when someone edits in PVE: a write carrying the revision of
// an older view must not reach PVE, and the stored view must catch up.
func TestFirewallRuleWriteRefusedWhenFirewallChanged(t *testing.T) {
	f := &fakeRuleServer{rules: []map[string]any{{"pos": 0, "type": "in", "action": "ACCEPT", "enable": 1, "dport": "22", "proto": "tcp"}}}
	svc, tgt, db := firewallWriteFixture(t, f)
	ctx := context.Background()
	in := FirewallRuleInput{Type: "in", Action: "ACCEPT", Enable: true, Revision: "stale"}
	pos := 0
	create := in
	create.Pos = &pos

	for name, err := range map[string]error{
		"update": svc.FirewallRuleUpdate(ctx, tgt, 0, in, Actor{}),
		"delete": svc.FirewallRuleDelete(ctx, tgt, 0, "stale", Actor{}),
		"insert": svc.FirewallRuleCreate(ctx, tgt, create, Actor{}),
	} {
		if e, ok := err.(*apperr.Error); !ok || e.HTTPStatus != http.StatusConflict {
			t.Errorf("%s: want a conflict, got %v", name, err)
		}
	}
	if err := svc.FirewallRuleDelete(ctx, tgt, 0, "", Actor{}); err == nil {
		t.Error("a delete without a revision must be refused")
	}
	if len(f.writes) != 0 {
		t.Fatalf("nothing may reach PVE: %v", f.writes)
	}
	snap, err := db.GetPVEFirewallSnapshot(ctx, tgt.ConnectionID, "lxc", "pve/101")
	if err != nil || snap.Hash == "h0" {
		t.Fatalf("the stored view must be refreshed: %+v %v", snap, err)
	}
	if err := svc.FirewallRuleDelete(ctx, tgt, 5, snap.Hash, Actor{}); err == nil {
		t.Error("a position past the end must be refused")
	}
}

// PVE puts every new rule at the top and reads `moveto` as "before that
// index": both have to be compensated for the rule to land where asked.
func TestFirewallRulePlacement(t *testing.T) {
	f := &fakeRuleServer{}
	svc, tgt, db := firewallWriteFixture(t, f)
	ctx := context.Background()
	add := func(dport string, pos *int, enable bool) {
		t.Helper()
		in := FirewallRuleInput{Type: "in", Action: "ACCEPT", Enable: enable, Proto: "tcp", Dport: dport, Pos: pos}
		if pos != nil && *pos > 0 {
			snap, err := db.GetPVEFirewallSnapshot(ctx, tgt.ConnectionID, "lxc", "pve/101")
			if err != nil {
				t.Fatal(err)
			}
			in.Revision = snap.Hash
		}
		if err := svc.FirewallRuleCreate(ctx, tgt, in, Actor{}); err != nil {
			t.Fatal(err)
		}
	}
	move := func(from, to int) {
		t.Helper()
		snap, err := db.GetPVEFirewallSnapshot(ctx, tgt.ConnectionID, "lxc", "pve/101")
		if err != nil {
			t.Fatal(err)
		}
		in := FirewallRuleInput{Type: "in", Action: "ACCEPT", Enable: true, MoveTo: &to, Revision: snap.Hash}
		if err := svc.FirewallRuleUpdate(ctx, tgt, from, in, Actor{}); err != nil {
			t.Fatal(err)
		}
	}
	want := func(order string) {
		t.Helper()
		if got := f.dports(); got != order {
			t.Fatalf("rules = %q, want %q", got, order)
		}
	}

	add("1", nil, true)
	add("2", nil, true)
	add("3", nil, false)
	want("1 2 3(off)")
	zero, one := 0, 1
	add("0", &zero, true)
	want("0 1 2 3(off)")
	add("9", &one, true)
	want("0 9 1 2 3(off)")
	move(1, 2) // down by one
	want("0 1 9 2 3(off)")
	move(2, 1) // up by one
	want("0 9 1 2 3(off)")

	snap, _ := db.GetPVEFirewallSnapshot(ctx, tgt.ConnectionID, "lxc", "pve/101")
	bad := 9
	if err := svc.FirewallRuleUpdate(ctx, tgt, 0, FirewallRuleInput{Type: "in", Action: "ACCEPT", MoveTo: &bad, Revision: snap.Hash}, Actor{}); err == nil {
		t.Fatal("a target past the end must be refused")
	}
	neg := -1
	if err := svc.FirewallRuleCreate(ctx, tgt, FirewallRuleInput{Type: "in", Action: "ACCEPT", Pos: &neg}, Actor{}); err == nil {
		t.Fatal("a negative insert position must be refused")
	}
}
