package exposure

import (
	"context"
	"encoding/json"
	"net/netip"
	"strconv"

	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/models"
	"github.com/serversupervisor/server/internal/pvefirewall"
)

// internetProbe stands for "any source on the internet" when the Proxmox
// firewall is asked whether a listener is reachable (TEST-NET-3, never routed).
var internetProbe = netip.MustParseAddr("203.0.113.10")

// FirewallEval answers, for one host, what the guest's Proxmox firewall does to
// an inbound connection from the internet: a pvefirewall.Result* value.
type FirewallEval func(proto string, port int) string

// FirewallResolver returns the evaluator of a host, or nil when nothing can be
// said about it (no confirmed guest link, firewall unreadable).
type FirewallResolver interface {
	ForHost(ctx context.Context, hostID string) FirewallEval
}

// FirewallRepository is what PVEFirewallResolver reads. *database.DB satisfies it.
type FirewallRepository interface {
	ListConfirmedGuestFirewallRefs(ctx context.Context) ([]database.GuestFirewallRef, error)
	ListPVEFirewallSnapshots(ctx context.Context, connID string) ([]database.PVEFirewallSnapshot, error)
}

// PVEFirewallResolver evaluates the stored Proxmox firewall of the guest behind
// a host (reached through a confirmed guest link).
type PVEFirewallResolver struct{ repo FirewallRepository }

func NewPVEFirewallResolver(repo FirewallRepository) *PVEFirewallResolver {
	return &PVEFirewallResolver{repo: repo}
}

func (r *PVEFirewallResolver) ForHost(ctx context.Context, hostID string) FirewallEval {
	refs, err := r.repo.ListConfirmedGuestFirewallRefs(ctx)
	if err != nil {
		return nil
	}
	var ref *database.GuestFirewallRef
	for i := range refs {
		if refs[i].HostID == hostID {
			ref = &refs[i]
			break
		}
	}
	if ref == nil {
		return nil
	}
	rows, err := r.repo.ListPVEFirewallSnapshots(ctx, ref.ConnectionID)
	if err != nil {
		return nil
	}
	guestRef := ref.NodeName + "/" + strconv.Itoa(ref.VMID)
	var cluster, guest *database.PVEFirewallSnapshot
	for i := range rows {
		switch {
		case rows[i].ScopeKind == "cluster":
			cluster = &rows[i]
		case rows[i].ScopeKind == ref.GuestType && rows[i].ScopeRef == guestRef:
			guest = &rows[i]
		}
	}
	if cluster == nil || guest == nil || cluster.AccessStatus != database.PVEFirewallAccessOK ||
		guest.AccessStatus != database.PVEFirewallAccessOK {
		return nil
	}
	var c, g pvefirewall.Snapshot
	if json.Unmarshal(cluster.Data, &c) != nil || json.Unmarshal(guest.Data, &g) != nil {
		return nil
	}
	return func(proto string, port int) string {
		return pvefirewall.Evaluate(g, c, pvefirewall.Query{Src: internetProbe, Proto: proto, DPort: port}).Result
	}
}

// applyFirewall records, on each listener-based finding, what the guest's
// Proxmox firewall does to it (evidence "pve_firewall"). A listener the
// firewall denies from the internet is still reported — the rule could be
// removed any time — but one severity lower, since it is not reachable today.
func applyFirewall(eval FirewallEval, findings []database.ExposureFindingInput) {
	if eval == nil {
		return
	}
	for i := range findings {
		f := &findings[i]
		port, ok := evidencePort(f.Evidence["port"])
		proto, _ := f.Evidence["proto"].(string)
		if !ok || (proto != "tcp" && proto != "udp") {
			continue
		}
		result := eval(proto, port)
		f.Evidence["pve_firewall"] = result
		if result == pvefirewall.ResultDenied {
			f.Severity = lowerSeverity(f.Severity)
		}
	}
}

func evidencePort(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case int64:
		return int(n), true
	case float64:
		return int(n), true
	}
	return 0, false
}

func lowerSeverity(s string) string {
	switch s {
	case models.ExposureSeverityCritical:
		return models.ExposureSeverityHigh
	case models.ExposureSeverityHigh:
		return models.ExposureSeverityMedium
	case models.ExposureSeverityMedium:
		return models.ExposureSeverityLow
	}
	return s
}
