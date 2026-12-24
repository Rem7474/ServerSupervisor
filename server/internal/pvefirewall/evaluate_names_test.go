package pvefirewall

import (
	"net/netip"
	"testing"

	"github.com/serversupervisor/server/internal/proxmoxclient"
)

// Name resolution follows pve-firewall: guest first for a bare name.
func TestObjectNameResolution(t *testing.T) {
	alias := func(name, cidr string) proxmoxclient.PVEFirewallAlias {
		return proxmoxclient.PVEFirewallAlias{Name: name, CIDR: cidr}
	}
	set := func(name, cidr string) proxmoxclient.PVEFirewallIPSet {
		return proxmoxclient.PVEFirewallIPSet{Name: name, Entries: []proxmoxclient.PVEFirewallIPSetItem{{CIDR: cidr}}}
	}
	cluster := Snapshot{
		Aliases: []proxmoxclient.PVEFirewallAlias{alias("lan", "10.0.0.0/24"), alias("both", "10.0.1.0/24")},
		IPSets:  []proxmoxclient.PVEFirewallIPSet{set("admins", "10.0.0.5")},
	}
	guest := Snapshot{Aliases: []proxmoxclient.PVEFirewallAlias{alias("both", "10.0.2.0/24")}}
	ip := netip.MustParseAddr
	cases := []struct {
		spec, addr string
		want       tri
	}{
		{"lan", "10.0.0.9", yes},
		{"LAN", "10.0.0.9", yes},
		{"dc/lan", "10.0.0.9", yes},
		{"guest/lan", "10.0.0.9", maybe},
		{"both", "10.0.2.9", yes},
		{"both", "10.0.1.9", no},
		{"dc/both", "10.0.1.9", yes},
		{"+admins", "10.0.0.5", yes},
		{"+dc/admins", "10.0.0.5", yes},
		{"+guest/admins", "10.0.0.5", maybe},
		{"nope", "10.0.0.5", maybe},
	}
	for _, c := range cases {
		if got := matchAddr(c.spec, guest, cluster, ip(c.addr)); got != c.want {
			t.Errorf("%s / %s = %v, want %v", c.spec, c.addr, got, c.want)
		}
	}
}
