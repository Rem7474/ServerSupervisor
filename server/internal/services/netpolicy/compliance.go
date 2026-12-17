package netpolicy

import (
	"context"
	"net/netip"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/serversupervisor/server/internal/apperr"
	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/models"
)

// Compliance compares what the policy declares with what hosts report: a
// finding is a gap between the two. Findings are a pure function of the stored
// zones, flows, hosts and listeners, computed on read; only an
// acknowledgement is stored.

// Finding codes.
const (
	FindingHostWithoutZone      = "host_without_zone"
	FindingListenerNotInPolicy  = "listener_not_in_policy"
	FindingZoneMemberUnfiltered = "zone_member_unfiltered"
	FindingFlowNotEnforced      = "flow_declared_not_enforced"
)

// Finding severities.
const (
	SeverityHigh   = "high"
	SeverityMedium = "medium"
	SeverityLow    = "low"
)

// ComplianceRepository is the part of the data port the compliance check needs.
type ComplianceRepository interface {
	GetAllHosts(ctx context.Context) ([]models.Host, error)
	ListHostListeners(ctx context.Context, hostID string) ([]models.HostListener, error)
	ListNetworkPolicyAcks(ctx context.Context) ([]database.NetworkPolicyAck, error)
	SetNetworkPolicyAck(ctx context.Context, a database.NetworkPolicyAck) error
	DeleteNetworkPolicyAck(ctx context.Context, code, subject string) (bool, error)
	ListConfirmedGuestFirewallRefs(ctx context.Context) ([]database.GuestFirewallRef, error)
	ListPVEFirewallSnapshots(ctx context.Context, connID string) ([]database.PVEFirewallSnapshot, error)
}

// Finding is one gap between the policy and the observed state.
type Finding struct {
	Code     string                     `json:"code"`
	Severity string                     `json:"severity"`
	Subject  string                     `json:"subject"` // stable key: host id, or host id + listener
	HostID   string                     `json:"host_id"`
	HostName string                     `json:"host_name"`
	Zone     string                     `json:"zone,omitempty"`
	Detail   map[string]any             `json:"detail,omitempty"`
	Ack      *database.NetworkPolicyAck `json:"ack,omitempty"`
}

// ComplianceReport lists findings, most severe first. Open counts the
// unacknowledged ones.
type ComplianceReport struct {
	At       time.Time `json:"at"`
	Findings []Finding `json:"findings"`
	Open     int       `json:"open"`
	// Configured is false until at least one zone has a member: with no
	// declared membership every host would be flagged, which says nothing.
	Configured bool `json:"configured"`
}

// EnableCompliance wires the host and listener source.
func (s *Service) EnableCompliance(repo ComplianceRepository) { s.compliance = repo }

var severityRank = map[string]int{SeverityHigh: 0, SeverityMedium: 1, SeverityLow: 2}

// Compliance evaluates the policy against the reported state.
func (s *Service) Compliance(ctx context.Context) (*ComplianceReport, error) {
	if s.compliance == nil {
		return nil, apperr.Failed("compliance is not available")
	}
	zones, err := s.repo.ListNetworkZones(ctx)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	flows, err := s.repo.ListNetworkFlowRules(ctx)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	hosts, err := s.compliance.GetAllHosts(ctx)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	acks, err := s.compliance.ListNetworkPolicyAcks(ctx)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	listeners := map[string][]models.HostListener{}
	for _, h := range hosts {
		ls, err := s.compliance.ListHostListeners(ctx, h.ID)
		if err != nil {
			return nil, apperr.Internal(err)
		}
		listeners[h.ID] = ls
	}

	rep := &ComplianceReport{At: s.now().UTC(), Findings: []Finding{}}
	for _, z := range zones {
		if len(z.Members) > 0 {
			rep.Configured = true
		}
	}
	if rep.Configured {
		enf, err := s.loadEnforcement(ctx)
		if err != nil {
			return nil, err
		}
		rep.Findings = EvaluateCompliance(zones, flows, hosts, listeners, enf, rep.At)
	}
	byKey := map[string]database.NetworkPolicyAck{}
	for _, a := range acks {
		byKey[a.Code+"\x00"+a.Subject] = a
	}
	for i := range rep.Findings {
		f := &rep.Findings[i]
		if a, ok := byKey[f.Code+"\x00"+f.Subject]; ok {
			f.Ack = &a
		} else {
			rep.Open++
		}
	}
	return rep, nil
}

// EvaluateCompliance is the pure rule set. Hosts are judged by address: the
// zone a host belongs to is the zone claiming its IP.
func EvaluateCompliance(zones []database.NetworkZone, flows []database.NetworkFlowRule, hosts []models.Host,
	listeners map[string][]models.HostListener, enf map[string]Enforcement, now time.Time) []Finding {
	idx := newZoneIndex(zones, hosts)
	out := []Finding{}
	for _, h := range hosts {
		addr, err := netip.ParseAddr(h.IPAddress)
		if err != nil {
			continue // a host with no address cannot be placed: nothing to say
		}
		zone := idx.zoneOf(addr)
		if zone == nil {
			out = append(out, Finding{Code: FindingHostWithoutZone, Severity: SeverityLow, Subject: h.ID,
				HostID: h.ID, HostName: h.Name, Detail: map[string]any{"address": addr.String()}})
			continue
		}
		if e, ok := enf[h.ID]; ok && e.Readable && !e.Active {
			out = append(out, Finding{Code: FindingZoneMemberUnfiltered, Severity: SeverityMedium, Subject: h.ID,
				HostID: h.ID, HostName: h.Name, Zone: zone.Key,
				Detail: map[string]any{"guest": e.Guest}})
		}
		seen := map[string]bool{}
		for _, l := range listeners[h.ID] {
			if l.Scope == "loopback" {
				continue
			}
			key := l.Proto + "/" + strconv.Itoa(l.Port)
			if seen[key] {
				continue // the same port on IPv4 and IPv6 is one finding
			}
			seen[key] = true
			if flowCoversListener(flows, h, addr, zone.Key, l, now) {
				continue
			}
			sev := SeverityMedium
			if sensitivePorts[l.Port] {
				sev = SeverityHigh
			}
			out = append(out, Finding{Code: FindingListenerNotInPolicy, Severity: sev, Subject: h.ID + ":" + key,
				HostID: h.ID, HostName: h.Name, Zone: zone.Key,
				Detail: map[string]any{"proto": l.Proto, "port": l.Port, "process": l.Process, "bind_ip": l.BindIP}})
		}
	}
	out = append(out, notEnforcedFlows(flows, hosts, idx, enf, now)...)
	sort.SliceStable(out, func(i, j int) bool {
		if severityRank[out[i].Severity] != severityRank[out[j].Severity] {
			return severityRank[out[i].Severity] < severityRank[out[j].Severity]
		}
		if out[i].HostName != out[j].HostName {
			return out[i].HostName < out[j].HostName
		}
		return out[i].Subject < out[j].Subject
	})
	return out
}

// flowCoversListener reports whether an enabled, active, unexpired flow lets
// traffic reach the listener's port on this host.
func flowCoversListener(flows []database.NetworkFlowRule, h models.Host, addr netip.Addr, zoneKey string,
	l models.HostListener, now time.Time) bool {
	for _, f := range flows {
		if !f.Enabled || f.Status != "active" || (f.ExpiresAt != nil && !f.ExpiresAt.After(now)) {
			continue
		}
		if f.Proto != "any" && f.Proto != l.Proto {
			continue
		}
		if !endpointIsHost(f.DstKind, f.DstRef, h, addr, zoneKey) {
			continue
		}
		if f.Proto == "any" || portListContains(f.Ports, l.Port) {
			return true
		}
	}
	return false
}

func endpointIsHost(kind, ref string, h models.Host, addr netip.Addr, zoneKey string) bool {
	switch kind {
	case "zone":
		return ref == zoneKey
	case "host":
		return ref == h.ID
	case "ip":
		a, err := netip.ParseAddr(ref)
		return err == nil && a == addr
	case "cidr":
		p, err := netip.ParsePrefix(ref)
		return err == nil && p.Contains(addr)
	}
	return false
}

// portListContains reads the normalised form "80,443,8000:8100". An empty list
// matches nothing: a tcp/udp flow without ports is refused at creation.
func portListContains(list string, port int) bool {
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
		if port >= l && port <= h {
			return true
		}
	}
	return false
}

// AckFinding accepts a finding on purpose. The reason is mandatory.
func (s *Service) AckFinding(ctx context.Context, a Actor, code, subject, reason string) error {
	if s.compliance == nil {
		return apperr.Failed("compliance is not available")
	}
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return apperr.Validation("a reason is required: say why this is accepted")
	}
	if !knownFindingCodes[code] {
		return apperr.Validation("unknown finding code")
	}
	if strings.TrimSpace(subject) == "" {
		return apperr.Validation("subject is required")
	}
	if err := s.compliance.SetNetworkPolicyAck(ctx, database.NetworkPolicyAck{Code: code, Subject: subject, Reason: reason, AckedBy: a.Username}); err != nil {
		return apperr.Internal(err)
	}
	s.audit(ctx, a, "network_policy_finding_ack", code+" "+subject+": "+reason, nil)
	return nil
}

// UnackFinding withdraws an acknowledgement.
func (s *Service) UnackFinding(ctx context.Context, a Actor, code, subject string) error {
	if s.compliance == nil {
		return apperr.Failed("compliance is not available")
	}
	ok, err := s.compliance.DeleteNetworkPolicyAck(ctx, code, subject)
	if err != nil {
		return apperr.Internal(err)
	}
	if !ok {
		return apperr.NotFound("acknowledgement not found")
	}
	s.audit(ctx, a, "network_policy_finding_unack", code+" "+subject, nil)
	return nil
}

var knownFindingCodes = map[string]bool{
	FindingHostWithoutZone: true, FindingListenerNotInPolicy: true,
	FindingZoneMemberUnfiltered: true, FindingFlowNotEnforced: true,
}
