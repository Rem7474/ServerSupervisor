package proxmoxclient

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestFirewallObjectWrites(t *testing.T) {
	var method, path, query string
	var form url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		method, path, query, form = r.Method, r.URL.EscapedPath(), r.URL.RawQuery, r.PostForm
		_, _ = w.Write([]byte(`{"data":[{"macro":"HTTPS","descr":"Secure web"}]}`))
	}))
	t.Cleanup(srv.Close)
	c := New(srv.URL, "u@pve!t", "s", false)
	cluster := FirewallScope{Kind: FirewallCluster}
	guest := FirewallScope{Kind: FirewallLXC, Node: "pve1", VMID: 7}
	group := FirewallScope{Kind: FirewallCluster, Group: "web"}

	for _, tc := range []struct {
		name         string
		do           func() error
		method, path string
		form         map[string]string
	}{
		{"options", func() error { return c.SetFirewallOptions(guest, url.Values{"enable": {"1"}}) },
			http.MethodPut, "/nodes/pve1/lxc/7/firewall/options", map[string]string{"enable": "1"}},
		{"alias create", func() error { return c.CreateFirewallAlias(cluster, "lan", "10.0.0.0/24", "home") },
			http.MethodPost, "/cluster/firewall/aliases", map[string]string{"name": "lan", "cidr": "10.0.0.0/24", "comment": "home"}},
		{"alias update", func() error { return c.UpdateFirewallAlias(guest, "lan", "10.0.1.0/24", "") },
			http.MethodPut, "/nodes/pve1/lxc/7/firewall/aliases/lan", map[string]string{"cidr": "10.0.1.0/24"}},
		{"alias delete", func() error { return c.DeleteFirewallAlias(cluster, "lan") },
			http.MethodDelete, "/cluster/firewall/aliases/lan", nil},
		{"ipset create", func() error { return c.CreateFirewallIPSet(cluster, "trusted", "c") },
			http.MethodPost, "/cluster/firewall/ipset", map[string]string{"name": "trusted", "comment": "c"}},
		{"ipset delete", func() error { return c.DeleteFirewallIPSet(cluster, "trusted") },
			http.MethodDelete, "/cluster/firewall/ipset/trusted", nil},
		{"entry add", func() error { return c.AddFirewallIPSetEntry(cluster, "trusted", "10.0.0.0/8", "", true) },
			http.MethodPost, "/cluster/firewall/ipset/trusted", map[string]string{"cidr": "10.0.0.0/8", "nomatch": "1"}},
		// The slash of a network is part of one path segment.
		{"entry update", func() error { return c.UpdateFirewallIPSetEntry(cluster, "trusted", "10.0.0.0/8", "x", false) },
			http.MethodPut, "/cluster/firewall/ipset/trusted/10.0.0.0%2F8", map[string]string{"comment": "x", "nomatch": "0"}},
		{"entry delete", func() error { return c.DeleteFirewallIPSetEntry(cluster, "trusted", "10.0.0.0/8") },
			http.MethodDelete, "/cluster/firewall/ipset/trusted/10.0.0.0%2F8", nil},
		{"group create", func() error { return c.CreateFirewallGroup("web", "c") },
			http.MethodPost, "/cluster/firewall/groups", map[string]string{"group": "web", "comment": "c"}},
		{"group delete", func() error { return c.DeleteFirewallGroup("web") },
			http.MethodDelete, "/cluster/firewall/groups/web", nil},
		{"group rule create", func() error { return c.CreateFirewallRule(group, FirewallRuleSpec{Type: "in", Action: "ACCEPT"}) },
			http.MethodPost, "/cluster/firewall/groups/web", map[string]string{"type": "in"}},
		{"group rule update", func() error {
			return c.UpdateFirewallRule(group, 1, FirewallRuleSpec{Type: "in", Action: "DROP"}, "")
		}, http.MethodPut, "/cluster/firewall/groups/web/1", map[string]string{"action": "DROP"}},
		{"group rule delete", func() error { return c.DeleteFirewallRule(group, 0, "") },
			http.MethodDelete, "/cluster/firewall/groups/web/0", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.do(); err != nil {
				t.Fatal(err)
			}
			if method != tc.method || path != tc.path {
				t.Fatalf("got %s %s?%s, want %s %s", method, path, query, tc.method, tc.path)
			}
			for k, want := range tc.form {
				if got := form.Get(k); got != want {
					t.Errorf("%s = %q, want %q", k, got, want)
				}
			}
		})
	}

	macros, err := c.GetFirewallMacros()
	if err != nil || len(macros) != 1 || macros[0].Macro != "HTTPS" {
		t.Fatalf("macros = %+v, %v", macros, err)
	}

	method = ""
	bad := FirewallScope{Kind: FirewallNode, Node: "pve1"}
	for name, err := range map[string]error{
		"no option":          c.SetFirewallOptions(cluster, url.Values{}),
		"bad option scope":   c.SetFirewallOptions(FirewallScope{Kind: "x"}, url.Values{"enable": {"1"}}),
		"node alias":         c.CreateFirewallAlias(bad, "lan", "10.0.0.1", ""),
		"alias name":         c.CreateFirewallAlias(cluster, "../x", "10.0.0.1", ""),
		"alias update empty": c.UpdateFirewallAlias(cluster, "", "10.0.0.1", ""),
		"alias delete empty": c.DeleteFirewallAlias(cluster, ""),
		"alias delete bad":   c.DeleteFirewallAlias(cluster, "a/b"),
		"ipset name":         c.CreateFirewallIPSet(cluster, "a b", ""),
		"ipset delete empty": c.DeleteFirewallIPSet(cluster, ""),
		"entry add empty":    c.AddFirewallIPSetEntry(cluster, "", "10.0.0.1", "", false),
		"entry empty cidr":   c.DeleteFirewallIPSetEntry(cluster, "t", ""),
		"entry node":         c.DeleteFirewallIPSetEntry(bad, "t", "10.0.0.1"),
		"group name":         c.CreateFirewallGroup("a/b", ""),
		"group delete":       c.DeleteFirewallGroup(".."),
		"group on a guest":   c.DeleteFirewallRule(FirewallScope{Kind: FirewallLXC, Node: "pve1", VMID: 1, Group: "web"}, 0, ""),
	} {
		if err == nil {
			t.Errorf("%s must be refused", name)
		}
	}
	if method != "" {
		t.Fatalf("a refused call reached PVE: %s %s", method, path)
	}
}
