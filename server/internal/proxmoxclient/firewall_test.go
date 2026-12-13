package proxmoxclient

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// fwServer serves canned PVE firewall answers keyed by request path and
// records every path asked for. Unknown paths answer 404 so a client that
// builds a wrong URL fails loudly.
func fwServer(t *testing.T, routes map[string]string, status map[string]int) (*Client, func() []string) {
	t.Helper()
	var mu sync.Mutex
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seen = append(seen, r.Method+" "+r.URL.Path)
		mu.Unlock()
		if r.Method != http.MethodGet {
			t.Errorf("firewall client must be read-only, got %s %s", r.Method, r.URL.Path)
		}
		p := strings.TrimPrefix(r.URL.Path, "/api2/json")
		if code, ok := status[p]; ok {
			w.WriteHeader(code)
			_, _ = w.Write([]byte(`{"data":null,"message":"Permission check failed"}`))
			return
		}
		body, ok := routes[p]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return New(srv.URL+"/api2/json", "user@pve!t", "secret", false), func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), seen...)
	}
}

func TestFirewallScopePaths(t *testing.T) {
	routes := map[string]string{
		"/cluster/firewall/options":            `{"data":{"enable":1,"policy_in":"DROP","policy_out":"ACCEPT"}}`,
		"/nodes/pve/firewall/options":          `{"data":{"enable":1,"nftables":1}}`,
		"/nodes/pve/lxc/105/firewall/options":  `{"data":{"enable":"1","policy_in":"DROP","ipfilter":0}}`,
		"/nodes/pve/qemu/200/firewall/options": `{"data":{}}`,
		"/nodes/pve-2.lan/firewall/options":    `{"data":{}}`,
		"/nodes/pve/lxc/105/firewall/rules":    `{"data":[]}`,
		"/nodes/pve/qemu/200/firewall/rules":   `{"data":[]}`,
		"/cluster/firewall/rules":              `{"data":[]}`,
		"/nodes/pve/firewall/rules":            `{"data":[]}`,
		"/nodes/pve-2.lan/firewall/rules":      `{"data":[]}`,
		"/nodes/pve/lxc/105/firewall/aliases":  `{"data":[]}`,
		"/nodes/pve/qemu/200/firewall/aliases": `{"data":[]}`,
		"/cluster/firewall/aliases":            `{"data":[]}`,
		"/nodes/pve/lxc/105/firewall/ipset":    `{"data":[]}`,
		"/cluster/firewall/ipset":              `{"data":[]}`,
		"/nodes/pve/qemu/200/firewall/ipset":   `{"data":[]}`,
		"/cluster/firewall/groups":             `{"data":[]}`,
	}
	c, _ := fwServer(t, routes, nil)
	scopes := []FirewallScope{
		{Kind: FirewallCluster},
		{Kind: FirewallNode, Node: "pve"},
		{Kind: FirewallNode, Node: "pve-2.lan"},
		{Kind: FirewallLXC, Node: "pve", VMID: 105},
		{Kind: FirewallQEMU, Node: "pve", VMID: 200},
	}
	for _, sc := range scopes {
		if _, err := c.GetFirewallOptions(sc); err != nil {
			t.Errorf("options %+v: %v", sc, err)
		}
		if _, err := c.GetFirewallRules(sc); err != nil {
			t.Errorf("rules %+v: %v", sc, err)
		}
		if sc.Kind == FirewallNode {
			continue
		}
		if _, err := c.GetFirewallAliases(sc); err != nil {
			t.Errorf("aliases %+v: %v", sc, err)
		}
		if _, err := c.GetFirewallIPSets(sc); err != nil {
			t.Errorf("ipsets %+v: %v", sc, err)
		}
	}
	if _, err := c.GetFirewallGroups(); err != nil {
		t.Errorf("groups: %v", err)
	}
}

func TestFirewallOptions_AbsentEnableIsNotDisabled(t *testing.T) {
	c, _ := fwServer(t, map[string]string{
		"/nodes/pve/lxc/105/firewall/options": `{"data":{"enable":"1","policy_in":"DROP"}}`,
		"/nodes/pve/lxc/106/firewall/options": `{"data":{"policy_in":"ACCEPT"}}`,
		"/nodes/pve/lxc/107/firewall/options": `{"data":{"enable":0}}`,
	}, nil)

	on, err := c.GetFirewallOptions(FirewallScope{Kind: FirewallLXC, Node: "pve", VMID: 105})
	if err != nil || on.Enable == nil || *on.Enable != 1 || on.PolicyIn != "DROP" {
		t.Fatalf("enabled guest = %+v, %v", on, err)
	}
	absent, err := c.GetFirewallOptions(FirewallScope{Kind: FirewallLXC, Node: "pve", VMID: 106})
	if err != nil || absent.Enable != nil {
		t.Fatalf("absent enable must stay nil, got %+v, %v", absent, err)
	}
	off, err := c.GetFirewallOptions(FirewallScope{Kind: FirewallLXC, Node: "pve", VMID: 107})
	if err != nil || off.Enable == nil || *off.Enable != 0 {
		t.Fatalf("explicit enable=0 must be non-nil zero, got %+v, %v", off, err)
	}
}

func TestFirewallRules_FullListIsUsedAsIs(t *testing.T) {
	c, seen := fwServer(t, map[string]string{
		"/nodes/pve/lxc/105/firewall/rules": `{"data":[
			{"pos":0,"type":"in","action":"ACCEPT","enable":1,"source":"+dmz","proto":"tcp","dport":"3000","comment":"ss:npm:12","digest":"d"},
			{"pos":"1","type":"group","action":"sg-ssh-admin","enable":"0"}
		]}`,
	}, nil)
	rules, err := c.GetFirewallRules(FirewallScope{Kind: FirewallLXC, Node: "pve", VMID: 105})
	if err != nil {
		t.Fatal(err)
	}
	if len(rules) != 2 {
		t.Fatalf("rules = %+v", rules)
	}
	if r := rules[0]; r.Pos != 0 || r.Type != "in" || r.Source != "+dmz" || r.Dport != "3000" || r.Comment != "ss:npm:12" || r.Enable != 1 {
		t.Errorf("rule 0 = %+v", r)
	}
	if r := rules[1]; r.Pos != 1 || r.Type != "group" || r.Action != "sg-ssh-admin" || r.Enable != 0 {
		t.Errorf("rule 1 = %+v (quoted numbers must parse)", r)
	}
	if got := seen(); len(got) != 1 {
		t.Errorf("a complete list must not trigger per-rule requests, got %v", got)
	}
}

func TestFirewallRules_SummaryListFetchesDetail(t *testing.T) {
	c, seen := fwServer(t, map[string]string{
		"/cluster/firewall/rules":   `{"data":[{"pos":0},{"pos":1}]}`,
		"/cluster/firewall/rules/0": `{"data":{"type":"in","action":"ACCEPT","enable":1,"dport":"8006","source":"+admin","iface":"vmbr0"}}`,
		"/cluster/firewall/rules/1": `{"data":{"type":"in","action":"DROP","enable":1}}`,
	}, nil)
	rules, err := c.GetFirewallRules(FirewallScope{Kind: FirewallCluster})
	if err != nil {
		t.Fatal(err)
	}
	if len(rules) != 2 || rules[0].Pos != 0 || rules[0].Dport != "8006" || rules[1].Pos != 1 || rules[1].Action != "DROP" {
		t.Fatalf("rules = %+v", rules)
	}
	if got := seen(); len(got) != 3 {
		t.Errorf("want list + 2 details, got %v", got)
	}
}

func TestFirewallIPSetsLoadEntries(t *testing.T) {
	c, _ := fwServer(t, map[string]string{
		"/cluster/firewall/ipset":       `{"data":[{"name":"admin","comment":"poste admin"},{"name":"dmz"}]}`,
		"/cluster/firewall/ipset/admin": `{"data":[{"cidr":"192.168.1.50/32","comment":"pc"},{"cidr":"192.168.1.51","nomatch":1}]}`,
		"/cluster/firewall/ipset/dmz":   `{"data":[{"cidr":"192.168.1.100"}]}`,
	}, nil)
	sets, err := c.GetFirewallIPSets(FirewallScope{Kind: FirewallCluster})
	if err != nil {
		t.Fatal(err)
	}
	if len(sets) != 2 || sets[0].Name != "admin" || len(sets[0].Entries) != 2 || sets[0].Entries[1].NoMatch != 1 || sets[1].Entries[0].CIDR != "192.168.1.100" {
		t.Fatalf("sets = %+v", sets)
	}
}

func TestFirewallGroupsLoadRules(t *testing.T) {
	c, _ := fwServer(t, map[string]string{
		"/cluster/firewall/groups":              `{"data":[{"group":"sg-ssh-admin","comment":"ssh"}]}`,
		"/cluster/firewall/groups/sg-ssh-admin": `{"data":[{"pos":0,"type":"in","action":"ACCEPT","enable":1,"proto":"tcp","dport":"22","source":"+admin"}]}`,
	}, nil)
	groups, err := c.GetFirewallGroups()
	if err != nil {
		t.Fatal(err)
	}
	if len(groups) != 1 || groups[0].Group != "sg-ssh-admin" || len(groups[0].Rules) != 1 || groups[0].Rules[0].Dport != "22" {
		t.Fatalf("groups = %+v", groups)
	}
}

func TestFirewall_PermissionDeniedIsDistinguishable(t *testing.T) {
	c, _ := fwServer(t, nil, map[string]int{"/cluster/firewall/options": http.StatusForbidden})
	_, err := c.GetFirewallOptions(FirewallScope{Kind: FirewallCluster})
	if err == nil || !IsPermissionDenied(err) {
		t.Fatalf("403 must be recognised as permission denied, got %v", err)
	}
	if !strings.Contains(err.Error(), "returned HTTP 403") {
		t.Errorf("message format changed: %q", err.Error())
	}

	c2, _ := fwServer(t, nil, nil) // everything 404
	_, err = c2.GetFirewallOptions(FirewallScope{Kind: FirewallCluster})
	if err == nil || IsPermissionDenied(err) {
		t.Fatalf("404 is a failure, not a permission problem: %v", err)
	}
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Status != http.StatusNotFound {
		t.Errorf("want *APIError 404, got %T %v", err, err)
	}
}

func TestFirewall_InvalidScopeNeverReachesTheNetwork(t *testing.T) {
	c, seen := fwServer(t, nil, nil)
	bad := []FirewallScope{
		{Kind: FirewallNode, Node: "../etc"},
		{Kind: FirewallNode, Node: "pve/../../x"},
		{Kind: FirewallNode, Node: ""},
		{Kind: FirewallLXC, Node: "pve", VMID: 0},
		{Kind: FirewallQEMU, Node: "pve", VMID: -3},
		{Kind: "bogus", Node: "pve"},
	}
	for _, sc := range bad {
		if _, err := c.GetFirewallOptions(sc); err == nil {
			t.Errorf("scope %+v must be rejected", sc)
		}
	}
	if _, err := c.GetFirewallIPSets(FirewallScope{Kind: FirewallNode, Node: "pve"}); err == nil {
		t.Error("node scope has no IP sets")
	}
	if _, err := c.GetFirewallAliases(FirewallScope{Kind: FirewallNode, Node: "pve"}); err == nil {
		t.Error("node scope has no aliases")
	}
	if got := seen(); len(got) != 0 {
		t.Errorf("rejected scopes must not issue requests, got %v", got)
	}
}

func TestFirewall_UnexpectedObjectNameIsRefused(t *testing.T) {
	c, seen := fwServer(t, map[string]string{
		"/cluster/firewall/ipset": `{"data":[{"name":"../../access/users"}]}`,
	}, nil)
	if _, err := c.GetFirewallIPSets(FirewallScope{Kind: FirewallCluster}); err == nil {
		t.Fatal("an IP set name that is not a plain identifier must be refused")
	}
	if got := seen(); len(got) != 1 {
		t.Errorf("only the list request may be sent, got %v", got)
	}
}
