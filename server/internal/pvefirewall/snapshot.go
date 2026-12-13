// Package pvefirewall models a point-in-time copy of the Proxmox VE firewall
// configuration of one scope (datacenter, node or guest) and compares two
// copies. It holds no I/O: collection lives in the Proxmox poller and storage
// in the database package.
package pvefirewall

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sort"

	"github.com/serversupervisor/server/internal/proxmoxclient"
)

// Snapshot is everything the firewall holds at one scope. IPSets, Aliases and
// Groups are empty where PVE has no such object at that level (node scope has
// neither IP sets nor aliases; groups exist only at datacenter level).
type Snapshot struct {
	Options *proxmoxclient.PVEFirewallOptions `json:"options,omitempty"`
	Rules   []proxmoxclient.PVEFirewallRule   `json:"rules"`
	IPSets  []proxmoxclient.PVEFirewallIPSet  `json:"ipsets"`
	Aliases []proxmoxclient.PVEFirewallAlias  `json:"aliases"`
	Groups  []proxmoxclient.PVEFirewallGroup  `json:"groups"`
	// NICs maps a guest network device ("net0") to whether its firewall flag
	// is set. A guest's firewall only filters traffic on devices where it is.
	// Empty outside guest scopes.
	NICs map[string]bool `json:"nics,omitempty"`
}

// Normalize returns a copy in canonical form: PVE digests removed (they change
// whenever PVE rewrites the file, even without a semantic change), rule
// positions zeroed (the slice order already carries them), and every
// unordered collection sorted. Rule order is preserved because the first
// matching rule wins.
func (s Snapshot) Normalize() Snapshot {
	out := Snapshot{
		Rules:   []proxmoxclient.PVEFirewallRule{},
		IPSets:  []proxmoxclient.PVEFirewallIPSet{},
		Aliases: []proxmoxclient.PVEFirewallAlias{},
		Groups:  []proxmoxclient.PVEFirewallGroup{},
	}
	if s.Options != nil {
		o := *s.Options
		o.Digest = ""
		out.Options = &o
	}
	out.Rules = normalizeRules(s.Rules)
	if len(s.NICs) > 0 {
		out.NICs = make(map[string]bool, len(s.NICs))
		for k, v := range s.NICs {
			out.NICs[k] = v
		}
	}
	for _, set := range s.IPSets {
		n := proxmoxclient.PVEFirewallIPSet{Name: set.Name, Comment: set.Comment}
		n.Entries = append([]proxmoxclient.PVEFirewallIPSetItem{}, set.Entries...)
		sort.Slice(n.Entries, func(i, j int) bool { return n.Entries[i].CIDR < n.Entries[j].CIDR })
		out.IPSets = append(out.IPSets, n)
	}
	sort.Slice(out.IPSets, func(i, j int) bool { return out.IPSets[i].Name < out.IPSets[j].Name })
	out.Aliases = append(out.Aliases, s.Aliases...)
	sort.Slice(out.Aliases, func(i, j int) bool { return out.Aliases[i].Name < out.Aliases[j].Name })
	for _, g := range s.Groups {
		out.Groups = append(out.Groups, proxmoxclient.PVEFirewallGroup{
			Group: g.Group, Comment: g.Comment, Rules: normalizeRules(g.Rules),
		})
	}
	sort.Slice(out.Groups, func(i, j int) bool { return out.Groups[i].Group < out.Groups[j].Group })
	return out
}

func normalizeRules(in []proxmoxclient.PVEFirewallRule) []proxmoxclient.PVEFirewallRule {
	out := make([]proxmoxclient.PVEFirewallRule, len(in))
	for i, r := range in {
		r.Digest = ""
		r.Pos = 0
		out[i] = r
	}
	return out
}

// Hash is a stable fingerprint of the normalized snapshot: two reads of an
// unchanged firewall hash identically, whatever order PVE listed the objects
// in and whatever digests it attached.
func (s Snapshot) Hash() string {
	b, _ := json.Marshal(s.Normalize()) // plain structs and strings: cannot fail
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
