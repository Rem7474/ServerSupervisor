package proxmoxclient

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

type recorded struct {
	method string
	path   string
	query  url.Values
	form   url.Values
}

func writeServer(t *testing.T, status int) (*Client, *recorded) {
	t.Helper()
	rec := &recorded{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		rec.method, rec.path, rec.query, rec.form = r.Method, r.URL.Path, r.URL.Query(), r.PostForm
		w.WriteHeader(status)
		_, _ = w.Write([]byte(`{"data":null}`))
	}))
	t.Cleanup(srv.Close)
	return New(srv.URL, "u@pve!t", "secret", false), rec
}

func TestCreateFirewallRule(t *testing.T) {
	c, rec := writeServer(t, http.StatusOK)
	err := c.CreateFirewallRule(FirewallScope{Kind: FirewallQEMU, Node: "pve1", VMID: 100},
		FirewallRuleSpec{Type: "in", Action: "ACCEPT", Enable: true, Proto: "tcp", Dport: "443", Comment: "web"})
	if err != nil {
		t.Fatal(err)
	}
	if rec.method != http.MethodPost || rec.path != "/nodes/pve1/qemu/100/firewall/rules" {
		t.Fatalf("got %s %s", rec.method, rec.path)
	}
	for k, want := range map[string]string{"type": "in", "action": "ACCEPT", "enable": "1", "proto": "tcp", "dport": "443", "comment": "web"} {
		if got := rec.form.Get(k); got != want {
			t.Errorf("%s = %q, want %q", k, got, want)
		}
	}
	if rec.form.Has("source") || rec.form.Has("delete") || rec.form.Has("pos") {
		t.Errorf("empty optional fields must be omitted on create: %v", rec.form)
	}
}

func TestUpdateFirewallRuleClearsEmptyFields(t *testing.T) {
	c, rec := writeServer(t, http.StatusOK)
	err := c.UpdateFirewallRule(FirewallScope{Kind: FirewallNode, Node: "pve1"},
		3, FirewallRuleSpec{Type: "in", Action: "ACCEPT", Enable: true, Dport: "22"}, "abc")
	if err != nil {
		t.Fatal(err)
	}
	if rec.method != http.MethodPut || rec.path != "/nodes/pve1/firewall/rules/3" {
		t.Fatalf("got %s %s", rec.method, rec.path)
	}
	if rec.form.Has("moveto") || rec.form.Get("digest") != "abc" || rec.form.Get("dport") != "22" {
		t.Fatalf("form = %v", rec.form)
	}
	del := rec.form.Get("delete")
	if del == "" || del == "dport" {
		t.Fatalf("delete = %q, want every empty optional field", del)
	}
	if rec.form.Has("source") {
		t.Fatal("a cleared field must not also be set")
	}
}

func TestMoveFirewallRule(t *testing.T) {
	for _, tc := range []struct {
		from, to int
		moveto   string
	}{{3, 1, "1"}, {1, 2, "3"}, {0, 3, "4"}} {
		c, rec := writeServer(t, http.StatusOK)
		if err := c.MoveFirewallRule(FirewallScope{Kind: FirewallCluster}, tc.from, tc.to, "d"); err != nil {
			t.Fatal(err)
		}
		if rec.form.Get("moveto") != tc.moveto || rec.form.Get("digest") != "d" || rec.form.Has("type") {
			t.Errorf("%d -> %d: form = %v", tc.from, tc.to, rec.form)
		}
	}
	c, rec := writeServer(t, http.StatusOK)
	if err := c.MoveFirewallRule(FirewallScope{Kind: FirewallCluster}, 2, 2, ""); err != nil || rec.method != "" {
		t.Fatalf("a move in place must not reach PVE: %v %s", err, rec.method)
	}
	if err := c.MoveFirewallRule(FirewallScope{Kind: FirewallCluster}, -1, 0, ""); err == nil {
		t.Fatal("a negative position must be refused")
	}
	if err := c.MoveFirewallRule(FirewallScope{Kind: FirewallNode, Node: "../x"}, 0, 1, ""); err == nil {
		t.Fatal("an invalid node must be refused")
	}
}

func TestDeleteFirewallRuleUsesQuery(t *testing.T) {
	c, rec := writeServer(t, http.StatusOK)
	if err := c.DeleteFirewallRule(FirewallScope{Kind: FirewallLXC, Node: "pve1", VMID: 200}, 1, "d1"); err != nil {
		t.Fatal(err)
	}
	if rec.method != http.MethodDelete || rec.path != "/nodes/pve1/lxc/200/firewall/rules/1" || rec.query.Get("digest") != "d1" {
		t.Fatalf("got %s %s %v", rec.method, rec.path, rec.query)
	}
}

func TestFirewallWriteRejectsBadInputAndReportsDenied(t *testing.T) {
	c, _ := writeServer(t, http.StatusForbidden)
	if err := c.CreateFirewallRule(FirewallScope{Kind: FirewallNode, Node: "../x"}, FirewallRuleSpec{}); err == nil {
		t.Fatal("an invalid node name must be refused before any request")
	}
	if err := c.UpdateFirewallRule(FirewallScope{Kind: FirewallCluster}, -1, FirewallRuleSpec{}, ""); err == nil {
		t.Fatal("a negative position must be refused")
	}
	if err := c.DeleteFirewallRule(FirewallScope{Kind: FirewallCluster}, -1, ""); err == nil {
		t.Fatal("a negative position must be refused")
	}
	err := c.DeleteFirewallRule(FirewallScope{Kind: FirewallCluster}, 0, "")
	if !IsPermissionDenied(err) {
		t.Fatalf("a 403 must be recognised as permission denied, got %v", err)
	}
}
