//go:build linux

// host_firewall.go summarises the host's own input filtering (nftables, else
// iptables). Read-only, and deliberately no verdict per port: the report gives
// the default policy and the number of rules, not an evaluation of them.
package collector

import (
	"context"
	"encoding/json"
	"os/exec"
	"strings"
	"time"
)

const hostFirewallTimeout = 5 * time.Second

// HostFirewall summarises the input filtering of the host itself.
type HostFirewall struct {
	Backend     string `json:"backend"`      // nftables | iptables
	InputPolicy string `json:"input_policy"` // drop | accept
	InputRules  int    `json:"input_rules"`
}

// runFirewallTool is a variable so tests run without nft or iptables.
var runFirewallTool = func(ctx context.Context, name string, args ...string) ([]byte, error) {
	return exec.CommandContext(ctx, name, args...).Output()
}

// collectHostFirewall returns nil when neither tool can be read (absent, or
// the agent lacks the privilege): unknown is never reported as unfiltered.
func collectHostFirewall(ctx context.Context) *HostFirewall {
	ctx, cancel := context.WithTimeout(ctx, hostFirewallTimeout)
	defer cancel()
	if out, err := runFirewallTool(ctx, "nft", "-j", "list", "ruleset"); err == nil {
		if fw := parseNftRuleset(out); fw != nil {
			return fw
		}
	}
	// No nft input chain: legacy iptables keeps its own tables.
	if out, err := runFirewallTool(ctx, "iptables", "-S", "INPUT"); err == nil {
		return parseIptablesInput(string(out))
	}
	return nil
}

// parseNftRuleset reads the base chains hooked on input. A drop policy on any
// of them drops by default, since every base chain must accept a packet.
// Returns nil when no chain filters input.
func parseNftRuleset(data []byte) *HostFirewall {
	type chainRef struct{ family, table, name string }
	var doc struct {
		Items []struct {
			Chain *struct {
				Family string `json:"family"`
				Table  string `json:"table"`
				Name   string `json:"name"`
				Type   string `json:"type"`
				Hook   string `json:"hook"`
				Policy string `json:"policy"`
			} `json:"chain"`
			Rule *struct {
				Family string `json:"family"`
				Table  string `json:"table"`
				Chain  string `json:"chain"`
			} `json:"rule"`
		} `json:"nftables"`
	}
	if json.Unmarshal(data, &doc) != nil {
		return nil
	}
	input := map[chainRef]bool{}
	fw := &HostFirewall{Backend: "nftables", InputPolicy: "accept"}
	for _, it := range doc.Items {
		c := it.Chain
		if c == nil || c.Type != "filter" || c.Hook != "input" || c.Family == "arp" || c.Family == "bridge" || c.Family == "netdev" {
			continue
		}
		input[chainRef{c.Family, c.Table, c.Name}] = true
		if c.Policy == "drop" {
			fw.InputPolicy = "drop"
		}
	}
	if len(input) == 0 {
		return nil
	}
	for _, it := range doc.Items {
		if r := it.Rule; r != nil && input[chainRef{r.Family, r.Table, r.Chain}] {
			fw.InputRules++
		}
	}
	return fw
}

// parseIptablesInput reads `iptables -S INPUT`.
func parseIptablesInput(out string) *HostFirewall {
	fw := &HostFirewall{Backend: "iptables"}
	for _, line := range strings.Split(out, "\n") {
		f := strings.Fields(line)
		switch {
		case len(f) == 3 && f[0] == "-P" && f[1] == "INPUT":
			fw.InputPolicy = strings.ToLower(f[2])
		case len(f) > 2 && f[0] == "-A" && f[1] == "INPUT":
			fw.InputRules++
		}
	}
	if fw.InputPolicy == "" {
		return nil
	}
	return fw
}
