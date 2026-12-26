package proxmoxclient

import (
	"fmt"
	"regexp"
)

// Read-only access to the Proxmox VE firewall configuration. Every call here
// is a GET; nothing in this file can change a rule. The token needs Sys.Audit
// on the node (cluster and node scopes) and VM.Audit on the guest (guest
// scope); a missing privilege surfaces as a 403 that IsPermissionDenied
// recognises, so a caller can report "insufficient rights" rather than a
// misleading "firewall disabled".

// FirewallScopeKind selects the level of the PVE firewall hierarchy.
type FirewallScopeKind string

const (
	FirewallCluster FirewallScopeKind = "cluster"
	FirewallNode    FirewallScopeKind = "node"
	FirewallLXC     FirewallScopeKind = "lxc"
	FirewallQEMU    FirewallScopeKind = "qemu"
)

// FirewallScope identifies where a firewall object lives: the datacenter, a
// node, or one guest. Node is required for every kind but cluster, VMID for
// the two guest kinds.
type FirewallScope struct {
	Kind FirewallScopeKind
	Node string
	VMID int
	// Group, with Kind FirewallCluster, addresses the rules of that security
	// group instead of the datacenter's own.
	Group string
}

var (
	firewallNodeRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.-]*$`)
	firewallNameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]*$`)
)

// prefix returns the API path of the scope's /firewall root, validating every
// caller-supplied segment so a node or name can never escape its position in
// the path.
func (s FirewallScope) prefix() (string, error) {
	switch s.Kind {
	case FirewallCluster:
		return "/cluster/firewall", nil
	case FirewallNode, FirewallLXC, FirewallQEMU:
		if !firewallNodeRe.MatchString(s.Node) {
			return "", fmt.Errorf("invalid node name %q", s.Node)
		}
		if s.Kind == FirewallNode {
			return fmt.Sprintf("/nodes/%s/firewall", s.Node), nil
		}
		if s.VMID <= 0 {
			return "", fmt.Errorf("invalid vmid %d", s.VMID)
		}
		return fmt.Sprintf("/nodes/%s/%s/%d/firewall", s.Node, s.Kind, s.VMID), nil
	default:
		return "", fmt.Errorf("unknown firewall scope kind %q", s.Kind)
	}
}

// rulesPath is the API path of the scope's rule list.
func (s FirewallScope) rulesPath() (string, error) {
	if s.Group != "" {
		if s.Kind != FirewallCluster || !firewallNameRe.MatchString(s.Group) {
			return "", fmt.Errorf("invalid security group %q", s.Group)
		}
		return "/cluster/firewall/groups/" + s.Group, nil
	}
	prefix, err := s.prefix()
	if err != nil {
		return "", err
	}
	return prefix + "/rules", nil
}

// supportsObjects reports whether the scope can hold IP sets and aliases. PVE
// has none at node level.
func (s FirewallScope) supportsObjects() bool { return s.Kind != FirewallNode }

// PVEFirewallOptions is the union of the options PVE exposes at the three
// levels (datacenter, node, guest). A pointer field is nil when the level does
// not report it, which matters: an absent "enable" takes a different default
// at each level, so it must not be read as "disabled".
type PVEFirewallOptions struct {
	Enable        *FlexInt `json:"enable,omitempty"`
	PolicyIn      string   `json:"policy_in,omitempty"`
	PolicyOut     string   `json:"policy_out,omitempty"`
	PolicyForward string   `json:"policy_forward,omitempty"`
	// Guest level.
	DHCP      *FlexInt `json:"dhcp,omitempty"`
	IPFilter  *FlexInt `json:"ipfilter,omitempty"`
	MACFilter *FlexInt `json:"macfilter,omitempty"`
	NDP       *FlexInt `json:"ndp,omitempty"`
	RADV      *FlexInt `json:"radv,omitempty"`
	// Node level.
	NFTables *FlexInt `json:"nftables,omitempty"`
	NoSmurfs *FlexInt `json:"nosmurfs,omitempty"`
	// Datacenter level.
	EBTables *FlexInt `json:"ebtables,omitempty"`
	Digest   string   `json:"digest,omitempty"`
}

// PVEFirewallRule is one firewall rule. For type "group" the Action field
// carries the name of the security group the rule includes.
type PVEFirewallRule struct {
	Pos       FlexInt `json:"pos"`
	Type      string  `json:"type"`
	Action    string  `json:"action"`
	Enable    FlexInt `json:"enable"`
	Source    string  `json:"source,omitempty"`
	Dest      string  `json:"dest,omitempty"`
	Proto     string  `json:"proto,omitempty"`
	Sport     string  `json:"sport,omitempty"`
	Dport     string  `json:"dport,omitempty"`
	Macro     string  `json:"macro,omitempty"`
	Iface     string  `json:"iface,omitempty"`
	Log       string  `json:"log,omitempty"`
	Comment   string  `json:"comment,omitempty"`
	ICMPType  string  `json:"icmp-type,omitempty"`
	IPVersion FlexInt `json:"ipversion,omitempty"`
	Digest    string  `json:"digest,omitempty"`
}

// PVEFirewallIPSet is a named IP set; Entries is filled by GetFirewallIPSets.
type PVEFirewallIPSet struct {
	Name    string                 `json:"name"`
	Comment string                 `json:"comment,omitempty"`
	Digest  string                 `json:"digest,omitempty"`
	Entries []PVEFirewallIPSetItem `json:"entries,omitempty"`
}

// PVEFirewallIPSetItem is one member of an IP set. NoMatch inverts it
// (an "!" entry that excludes the address from the set).
type PVEFirewallIPSetItem struct {
	CIDR    string  `json:"cidr"`
	Comment string  `json:"comment,omitempty"`
	NoMatch FlexInt `json:"nomatch,omitempty"`
}

// PVEFirewallAlias names an address or network.
type PVEFirewallAlias struct {
	Name    string `json:"name"`
	CIDR    string `json:"cidr"`
	Comment string `json:"comment,omitempty"`
}

// PVEFirewallGroup is a security group; Rules is filled by GetFirewallGroups.
type PVEFirewallGroup struct {
	Group   string            `json:"group"`
	Comment string            `json:"comment,omitempty"`
	Rules   []PVEFirewallRule `json:"rules,omitempty"`
}

// GetFirewallOptions returns the firewall options of a scope.
func (c *Client) GetFirewallOptions(scope FirewallScope) (*PVEFirewallOptions, error) {
	prefix, err := scope.prefix()
	if err != nil {
		return nil, err
	}
	var opts PVEFirewallOptions
	if err := c.get(prefix+"/options", &opts); err != nil {
		return nil, err
	}
	return &opts, nil
}

// GetFirewallRules returns a scope's rules in evaluation order. The list
// endpoint is documented as returning only each rule's position; if a rule
// comes back without its type, its detail is fetched so callers always get
// complete rules.
func (c *Client) GetFirewallRules(scope FirewallScope) ([]PVEFirewallRule, error) {
	path, err := scope.rulesPath()
	if err != nil {
		return nil, err
	}
	return c.getRules(path)
}

func (c *Client) getRules(path string) ([]PVEFirewallRule, error) {
	var rules []PVEFirewallRule
	if err := c.get(path, &rules); err != nil {
		return nil, err
	}
	for i := range rules {
		if rules[i].Type != "" {
			continue
		}
		var full PVEFirewallRule
		if err := c.get(fmt.Sprintf("%s/%d", path, int(rules[i].Pos)), &full); err != nil {
			return nil, err
		}
		full.Pos = rules[i].Pos
		rules[i] = full
	}
	return rules, nil
}

// GetFirewallIPSets returns a scope's IP sets with their entries (one extra
// request per set).
func (c *Client) GetFirewallIPSets(scope FirewallScope) ([]PVEFirewallIPSet, error) {
	prefix, err := scope.prefix()
	if err != nil {
		return nil, err
	}
	if !scope.supportsObjects() {
		return nil, fmt.Errorf("firewall scope %q has no IP sets", scope.Kind)
	}
	var sets []PVEFirewallIPSet
	if err := c.get(prefix+"/ipset", &sets); err != nil {
		return nil, err
	}
	for i := range sets {
		if !firewallNameRe.MatchString(sets[i].Name) {
			return nil, fmt.Errorf("unexpected IP set name %q", sets[i].Name)
		}
		var entries []PVEFirewallIPSetItem
		if err := c.get(prefix+"/ipset/"+sets[i].Name, &entries); err != nil {
			return nil, err
		}
		sets[i].Entries = entries
	}
	return sets, nil
}

// GetFirewallAliases returns a scope's aliases.
func (c *Client) GetFirewallAliases(scope FirewallScope) ([]PVEFirewallAlias, error) {
	prefix, err := scope.prefix()
	if err != nil {
		return nil, err
	}
	if !scope.supportsObjects() {
		return nil, fmt.Errorf("firewall scope %q has no aliases", scope.Kind)
	}
	var aliases []PVEFirewallAlias
	if err := c.get(prefix+"/aliases", &aliases); err != nil {
		return nil, err
	}
	return aliases, nil
}

// GetFirewallGroups returns the datacenter's security groups with their rules
// (one extra request per group). Groups only exist at datacenter level.
func (c *Client) GetFirewallGroups() ([]PVEFirewallGroup, error) {
	var groups []PVEFirewallGroup
	if err := c.get("/cluster/firewall/groups", &groups); err != nil {
		return nil, err
	}
	for i := range groups {
		if !firewallNameRe.MatchString(groups[i].Group) {
			return nil, fmt.Errorf("unexpected security group name %q", groups[i].Group)
		}
		rules, err := c.getRules("/cluster/firewall/groups/" + groups[i].Group)
		if err != nil {
			return nil, err
		}
		groups[i].Rules = rules
	}
	return groups, nil
}
