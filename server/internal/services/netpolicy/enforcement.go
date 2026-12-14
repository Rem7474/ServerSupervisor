package netpolicy

import (
	"context"
	"encoding/json"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/serversupervisor/server/internal/apperr"
	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/models"
	"github.com/serversupervisor/server/internal/pvefirewall"
)

// Enforcement is what the Proxmox firewall does for the guest behind a host,
// reached through a confirmed guest link. A host with no confirmed link, or
// whose firewall could not be read, has no entry: nothing is claimed about it.
type Enforcement struct {
	Guest                  string // "<node>/<vmid>"
	Readable               bool
	Active                 bool
	GuestSnap, ClusterSnap pvefirewall.Snapshot
}

// maxEvaluatedPorts bounds how many ports of a flow are checked one by one.
const maxEvaluatedPorts = 64

// maxEvaluatedSources bounds the concrete source addresses tried per flow.
const maxEvaluatedSources = 8

func (s *Service) loadEnforcement(ctx context.Context) (map[string]Enforcement, error) {
	refs, err := s.compliance.ListConfirmedGuestFirewallRefs(ctx)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	snaps := map[string][]database.PVEFirewallSnapshot{}
	out := map[string]Enforcement{}
	for _, r := range refs {
		rows, ok := snaps[r.ConnectionID]
		if !ok {
			if rows, err = s.compliance.ListPVEFirewallSnapshots(ctx, r.ConnectionID); err != nil {
				return nil, apperr.Internal(err)
			}
			snaps[r.ConnectionID] = rows
		}
		ref := r.NodeName + "/" + strconv.Itoa(r.VMID)
		e := Enforcement{Guest: ref}
		var cluster, guest *database.PVEFirewallSnapshot
		for i := range rows {
			switch {
			case rows[i].ScopeKind == "cluster":
				cluster = &rows[i]
			case rows[i].ScopeKind == r.GuestType && rows[i].ScopeRef == ref:
				guest = &rows[i]
			}
		}
		if cluster != nil && guest != nil && cluster.AccessStatus == "ok" && guest.AccessStatus == "ok" &&
			json.Unmarshal(cluster.Data, &e.ClusterSnap) == nil && json.Unmarshal(guest.Data, &e.GuestSnap) == nil {
			e.Readable = true
			e.Active = pvefirewall.GuestActive(e.ClusterSnap, e.GuestSnap)
		}
		out[r.HostID] = e
	}
	return out, nil
}

// notEnforcedFlows reports declared flows the Proxmox firewall drops: the
// destination is a host behind an active guest firewall and a concrete source
// of the flow is denied on a declared port. Sources and ports that cannot be
// enumerated (a CIDR, a wide range) and verdicts that are not "denied" stay
// silent: a doubtful verdict is never reported as a gap.
func notEnforcedFlows(flows []database.NetworkFlowRule, hosts []models.Host, idx zoneIndex,
	enf map[string]Enforcement, now time.Time) []Finding {
	out := []Finding{}
	for _, f := range flows {
		if !f.Enabled || f.Status != "active" || (f.ExpiresAt != nil && !f.ExpiresAt.After(now)) ||
			(f.Proto != "tcp" && f.Proto != "udp") {
			continue
		}
		ports := expandPorts(f.Ports)
		sources := flowSources(f, hosts, idx)
		if len(ports) == 0 || len(sources) == 0 {
			continue
		}
		for _, h := range hosts {
			e, ok := enf[h.ID]
			addr, err := netip.ParseAddr(h.IPAddress)
			if !ok || !e.Readable || !e.Active || err != nil {
				continue
			}
			zone := idx.zoneOf(addr)
			zoneKey := ""
			if zone != nil {
				zoneKey = zone.Key
			}
			if !endpointIsHost(f.DstKind, f.DstRef, h, addr, zoneKey) {
				continue
			}
			for _, p := range ports {
				for _, src := range sources {
					v := pvefirewall.Evaluate(e.GuestSnap, e.ClusterSnap, pvefirewall.Query{Src: src, Proto: f.Proto, DPort: p})
					if v.Result != pvefirewall.ResultDenied {
						continue
					}
					out = append(out, Finding{Code: FindingFlowNotEnforced, Severity: SeverityMedium,
						Subject: f.ID + ":" + h.ID + ":" + f.Proto + "/" + strconv.Itoa(p),
						HostID:  h.ID, HostName: h.Name, Zone: zoneKey,
						Detail: map[string]any{"flow": f.ID, "src": src.String(), "proto": f.Proto, "port": p, "rule": v.Rule, "reason": f.Reason}})
					break // one source is enough to show the gap on this port
				}
			}
		}
	}
	return out
}

// flowSources lists the concrete addresses a flow's source stands for.
func flowSources(f database.NetworkFlowRule, hosts []models.Host, idx zoneIndex) []netip.Addr {
	var out []netip.Addr
	add := func(a netip.Addr) {
		if len(out) < maxEvaluatedSources {
			out = append(out, a)
		}
	}
	addHost := func(id string) {
		if a, ok := idx.hostIPs[id]; ok {
			add(a)
		}
	}
	switch f.SrcKind {
	case "ip":
		if a, err := netip.ParseAddr(f.SrcRef); err == nil {
			add(a)
		}
	case "host":
		addHost(f.SrcRef)
	case "zone":
		for _, z := range idx.zones {
			if z.Key != f.SrcRef {
				continue
			}
			for _, m := range z.Members {
				switch m.Kind {
				case "ip":
					if a, err := netip.ParseAddr(m.Ref); err == nil {
						add(a)
					}
				case "host":
					addHost(m.Ref)
				}
			}
		}
	}
	return out
}

// expandPorts lists the ports of a normalised list, or nil when the list is
// too wide to check one by one.
func expandPorts(list string) []int {
	var out []int
	for _, part := range strings.Split(list, ",") {
		lo, hi, isRange := strings.Cut(part, ":")
		l, err := strconv.Atoi(lo)
		if err != nil {
			continue
		}
		h := l
		if isRange {
			if h, err = strconv.Atoi(hi); err != nil {
				continue
			}
		}
		for p := l; p <= h; p++ {
			if len(out) >= maxEvaluatedPorts {
				return nil
			}
			out = append(out, p)
		}
	}
	return out
}
