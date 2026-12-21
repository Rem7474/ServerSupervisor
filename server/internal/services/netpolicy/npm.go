package netpolicy

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/serversupervisor/server/internal/apperr"
	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/models"
)

// Flows derived from Nginx Proxy Manager: declaring a proxy host (domain to
// IP:port) is enough to declare the flow it needs.
//
// NPM becomes a path to the firewall, since whoever can create a proxy host
// opens a port. Three limits apply: a flow is declared outright only towards a
// zone marked "NPM allowed" and never to a sensitive port; anything else is
// stored as pending until an admin approves it; and a flow is always a single
// port, never a range.

// npmOwnerPrefix marks the owner of a flow derived from a proxy host.
const npmOwnerPrefix = "npm:"

// DefaultNPMGrace is how long a flow outlives its proxy host (removed or
// disabled) before it is deleted, so a brief disable does not flap the rule.
const DefaultNPMGrace = time.Hour

// sensitivePorts are never declared automatically.
var sensitivePorts = map[int]bool{
	22: true, 2375: true, 2376: true, 3306: true, 3389: true, 5432: true, 6379: true,
	8006: true, 8007: true, 1883: true, 8883: true, 27017: true,
}

// NPMRepository is the part of the data port the NPM derivation needs.
type NPMRepository interface {
	ListNPMConnections(ctx context.Context) ([]models.NPMConnection, error)
	ListNPMProxyHosts(ctx context.Context, connectionID string) ([]models.NPMProxyHost, error)
	GetAllHosts(ctx context.Context) ([]models.Host, error)
	GetNetworkTopologyConfig(ctx context.Context) (*models.NetworkTopologyConfig, error)
}

// NameResolver resolves a name to an address as a last resort. Nil disables
// it: an unresolved name is then reported, never guessed.
type NameResolver func(ctx context.Context, name string) (netip.Addr, bool)

// GuestLister returns the Proxmox guests with the addresses they currently
// hold, so a proxy host may name a guest that runs no agent.
type GuestLister func(ctx context.Context) ([]models.NetworkProxmoxGuestIP, error)

// NPMSyncResult summarises one reconciliation.
type NPMSyncResult struct {
	At         time.Time `json:"at"`
	Created    int       `json:"created"`
	Updated    int       `json:"updated"`
	Removed    int       `json:"removed"`
	Pending    int       `json:"pending"`
	Unresolved []string  `json:"unresolved"` // domains left out, each with the missing address
}

// npmState keeps the last result for the API.
type npmState struct {
	mu   sync.Mutex
	last *NPMSyncResult
}

// EnableNPM wires the proxy-host source. Without it SyncNPM is unavailable.
func (s *Service) EnableNPM(repo NPMRepository, resolve NameResolver, grace time.Duration) {
	s.npm, s.resolve = repo, resolve
	if grace <= 0 {
		grace = DefaultNPMGrace
	}
	s.grace = grace
}

// SetGuestLister wires the Proxmox guest inventory used to resolve backend
// names. Optional: without it guest names go to DNS.
func (s *Service) SetGuestLister(list GuestLister) { s.guests = list }

// guestAddresses maps each guest name to its IPv4 address. A name carried by
// several guests with different addresses is left out: guessing one would open
// a port towards the wrong machine.
func guestAddresses(guests []models.NetworkProxmoxGuestIP) map[string]netip.Addr {
	out := map[string]netip.Addr{}
	ambiguous := map[string]bool{}
	for _, g := range guests {
		name := strings.ToLower(g.Name)
		if name == "" {
			continue
		}
		for _, ip := range g.IPAddresses {
			a, err := netip.ParseAddr(ip)
			if err != nil || !a.Is4() {
				continue
			}
			if prev, ok := out[name]; ok && prev != a {
				ambiguous[name] = true
			}
			out[name] = a
			break
		}
	}
	for name := range ambiguous {
		delete(out, name)
	}
	return out
}

// LastNPMSync returns the result of the latest reconciliation, or nil.
func (s *Service) LastNPMSync() *NPMSyncResult {
	s.npmState.mu.Lock()
	defer s.npmState.mu.Unlock()
	return s.npmState.last
}

// zoneIndex answers "which zone is this address in".
type zoneIndex struct {
	zones   []database.NetworkZone
	hostIPs map[string]netip.Addr // host id -> address
}

func newZoneIndex(zones []database.NetworkZone, hosts []models.Host) zoneIndex {
	ips := map[string]netip.Addr{}
	for _, h := range hosts {
		if a, err := netip.ParseAddr(h.IPAddress); err == nil {
			ips[h.ID] = a
		}
	}
	return zoneIndex{zones: zones, hostIPs: ips}
}

// zoneOf returns the zone holding addr: an exact address or host first, then
// the most specific CIDR. Empty when no zone claims it.
func (z zoneIndex) zoneOf(addr netip.Addr) *database.NetworkZone {
	bestBits := -1
	var best *database.NetworkZone
	for i := range z.zones {
		for _, m := range z.zones[i].Members {
			switch m.Kind {
			case "ip":
				if a, err := netip.ParseAddr(m.Ref); err == nil && a == addr {
					return &z.zones[i]
				}
			case "host":
				if a, ok := z.hostIPs[m.Ref]; ok && a == addr {
					return &z.zones[i]
				}
			case "cidr":
				if p, err := netip.ParsePrefix(m.Ref); err == nil && p.Contains(addr) && p.Bits() > bestBits {
					bestBits, best = p.Bits(), &z.zones[i]
				}
			}
		}
	}
	return best
}

type derivedFlow struct {
	owner   string
	flow    database.NetworkFlowRule
	domains []string
}

// deriveNPMFlows turns proxy hosts into desired flows and decides, for each,
// whether it may be active outright. A proxy host with no usable backend is
// returned in unresolved.
func deriveNPMFlows(hosts []models.NPMProxyHost, npmAddr map[string]netip.Addr, idx zoneIndex,
	resolveBackend func(string) (netip.Addr, bool)) (out map[string]derivedFlow, unresolved []string) {
	out = map[string]derivedFlow{}
	for _, h := range hosts {
		if !h.NPMEnabled {
			continue
		}
		domains := strings.Join(h.DomainNames, ", ")
		src, srcOK := npmAddr[h.ConnectionID]
		dst, dstOK := resolveBackend(h.ForwardHost)
		switch {
		case !srcOK:
			unresolved = append(unresolved, domains+" (adresse de NPM inconnue)")
			continue
		case !dstOK:
			unresolved = append(unresolved, fmt.Sprintf("%s (backend « %s » introuvable)", domains, h.ForwardHost))
			continue
		case h.ForwardPort < 1 || h.ForwardPort > 65535:
			unresolved = append(unresolved, fmt.Sprintf("%s (port %d invalide)", domains, h.ForwardPort))
			continue
		}
		f := database.NetworkFlowRule{
			SrcKind: "ip", SrcRef: src.String(), DstKind: "ip", DstRef: dst.String(),
			Proto: "tcp", Ports: strconv.Itoa(h.ForwardPort), Origin: "npm",
			Owner:  npmOwnerPrefix + h.ID,
			Reason: "domaine " + domains + " via NPM", Enabled: true, Status: "active",
		}
		zone := idx.zoneOf(dst)
		switch {
		case zone == nil:
			f.Status, f.Enabled = "pending", false
		case !zone.NPMAllowed || zone.Key == "admin":
			f.Status, f.Enabled = "pending", false
		case sensitivePorts[h.ForwardPort]:
			f.Status, f.Enabled = "pending", false
		}
		out[f.Owner] = derivedFlow{owner: f.Owner, flow: f, domains: h.DomainNames}
	}
	return out, unresolved
}

// SyncNPM reconciles the flows derived from NPM with the current proxy hosts.
// Every creation, change and removal is audited as netpolicy_npm_derived.
func (s *Service) SyncNPM(ctx context.Context, a Actor) (*NPMSyncResult, error) {
	if s.npm == nil {
		return nil, apperr.Validation("NPM source is not configured")
	}
	conns, err := s.npm.ListNPMConnections(ctx)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	hosts, err := s.npm.GetAllHosts(ctx)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	zones, err := s.repo.ListNetworkZones(ctx)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	idx := newZoneIndex(zones, hosts)

	byName := map[string]netip.Addr{}
	for _, h := range hosts {
		a, err := netip.ParseAddr(h.IPAddress)
		if err != nil {
			continue
		}
		for _, n := range []string{h.Name, h.Hostname} {
			if n != "" {
				byName[strings.ToLower(n)] = a
			}
		}
	}
	// The guest inventory is read from Proxmox live, so only when a backend
	// name is matched by nothing cheaper.
	var guestsByName map[string]netip.Addr
	guestAddr := func(name string) (netip.Addr, bool) {
		if s.guests == nil {
			return netip.Addr{}, false
		}
		if guestsByName == nil {
			list, err := s.guests(ctx)
			if err != nil {
				slog.WarnContext(ctx, "network policy: Proxmox guest inventory unavailable", slog.Any("error", err))
			}
			guestsByName = guestAddresses(list)
		}
		a, ok := guestsByName[name]
		return a, ok
	}
	resolveBackend := func(name string) (netip.Addr, bool) {
		name = strings.TrimSpace(name)
		if a, err := netip.ParseAddr(name); err == nil {
			return a, true
		}
		if a, ok := byName[strings.ToLower(name)]; ok {
			return a, true
		}
		if a, ok := guestAddr(strings.ToLower(name)); ok {
			return a, true
		}
		if s.resolve != nil {
			return s.resolve(ctx, name)
		}
		return netip.Addr{}, false
	}

	npmAddr := map[string]netip.Addr{}
	var proxyHosts []models.NPMProxyHost
	hostByID := map[string]models.Host{}
	for _, h := range hosts {
		hostByID[h.ID] = h
	}
	// The reverse proxy declared in the topology settings is where NPM runs:
	// the address of last resort for a connection that names neither a linked
	// host nor an address literal.
	topoAddr, topoOK := s.topologyProxyAddress(ctx, hostByID)
	for _, c := range conns {
		if !c.Enabled {
			continue
		}
		if a, ok := npmAddress(c, hostByID); ok {
			npmAddr[c.ID] = a
		} else if topoOK {
			npmAddr[c.ID] = topoAddr
		}
		ph, err := s.npm.ListNPMProxyHosts(ctx, c.ID)
		if err != nil {
			return nil, apperr.Internal(err)
		}
		proxyHosts = append(proxyHosts, ph...)
	}

	desired, unresolved := deriveNPMFlows(proxyHosts, npmAddr, idx, resolveBackend)
	sort.Strings(unresolved)
	res := &NPMSyncResult{At: s.now(), Unresolved: unresolved}
	if res.Unresolved == nil {
		res.Unresolved = []string{}
	}

	existing, err := s.repo.ListNetworkFlowRules(ctx)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	have := map[string]database.NetworkFlowRule{}
	for _, f := range existing {
		if f.Origin == "npm" && strings.HasPrefix(f.Owner, npmOwnerPrefix) {
			have[f.Owner] = f
		}
	}

	for owner, d := range desired {
		cur, ok := have[owner]
		if !ok {
			d.flow.CreatedBy = "npm-sync"
			_, err := s.repo.CreateNetworkFlowRule(ctx, d.flow)
			s.audit(ctx, a, "netpolicy_npm_derived", "create "+describe(d.flow), err)
			if err != nil {
				return nil, apperr.Internal(err)
			}
			res.Created++
			if d.flow.Status == "pending" {
				res.Pending++
			}
			continue
		}
		delete(have, owner)
		upd := cur
		changed := false
		endpointChanged := cur.SrcRef != d.flow.SrcRef || cur.DstRef != d.flow.DstRef || cur.Ports != d.flow.Ports
		if endpointChanged {
			upd.SrcKind, upd.SrcRef, upd.DstKind, upd.DstRef, upd.Ports = d.flow.SrcKind, d.flow.SrcRef, d.flow.DstKind, d.flow.DstRef, d.flow.Ports
			// A flow whose target moved is judged again: an earlier approval
			// covered a different destination.
			upd.Status, upd.Enabled = d.flow.Status, d.flow.Enabled
			changed = true
		}
		if cur.Reason != d.flow.Reason {
			upd.Reason, changed = d.flow.Reason, true
		}
		// The proxy host is back: cancel a pending removal.
		if cur.ExpiresAt != nil {
			upd.ExpiresAt, changed = nil, true
		}
		if upd.Status == "pending" {
			res.Pending++
		}
		if !changed {
			continue
		}
		_, err := s.repo.UpdateNetworkFlowRule(ctx, upd)
		s.audit(ctx, a, "netpolicy_npm_derived", "update "+describe(upd), err)
		if err != nil {
			return nil, apperr.Internal(err)
		}
		res.Updated++
	}

	// Flows whose proxy host is gone or disabled: grace period, then removal.
	now := s.now()
	for _, cur := range have {
		if cur.ExpiresAt == nil {
			exp := now.Add(s.grace)
			cur.ExpiresAt = &exp
			_, err := s.repo.UpdateNetworkFlowRule(ctx, cur)
			s.audit(ctx, a, "netpolicy_npm_derived", fmt.Sprintf("scheduled removal %s at %s", describe(cur), exp.Format(time.RFC3339)), err)
			if err != nil {
				return nil, apperr.Internal(err)
			}
			res.Updated++
			continue
		}
		if cur.ExpiresAt.After(now) {
			continue
		}
		_, err := s.repo.DeleteNetworkFlowRule(ctx, cur.ID)
		s.audit(ctx, a, "netpolicy_npm_derived", "remove "+describe(cur), err)
		if err != nil {
			return nil, apperr.Internal(err)
		}
		res.Removed++
	}

	s.npmState.mu.Lock()
	s.npmState.last = res
	s.npmState.mu.Unlock()
	return res, nil
}

// topologyProxyAddress is the address of the reverse proxy configured for the
// network topology: its linked host's address, else the address typed there.
func (s *Service) topologyProxyAddress(ctx context.Context, hosts map[string]models.Host) (netip.Addr, bool) {
	cfg, err := s.npm.GetNetworkTopologyConfig(ctx)
	if err != nil || cfg == nil {
		return netip.Addr{}, false
	}
	if h, ok := hosts[cfg.RootHostID]; ok {
		if a, err := netip.ParseAddr(h.IPAddress); err == nil {
			return a, true
		}
	}
	if a, err := netip.ParseAddr(strings.TrimSpace(cfg.RootIP)); err == nil {
		return a, true
	}
	return netip.Addr{}, false
}

// npmAddress is the address NPM connects from: its linked host's address, or
// the API URL when that is an address literal.
func npmAddress(c models.NPMConnection, hosts map[string]models.Host) (netip.Addr, bool) {
	if c.HostID != nil {
		if h, ok := hosts[*c.HostID]; ok {
			if a, err := netip.ParseAddr(h.IPAddress); err == nil {
				return a, true
			}
		}
	}
	if u, err := url.Parse(c.APIURL); err == nil {
		if a, err := netip.ParseAddr(u.Hostname()); err == nil {
			return a, true
		}
	}
	return netip.Addr{}, false
}

// AutoSyncNPM is the background entry point. It does nothing until the policy
// has members: without zones to place backends in, every proxy host would
// become a pending flow and bury the real ones.
func (s *Service) AutoSyncNPM(ctx context.Context) error {
	if s.npm == nil {
		return nil
	}
	zones, err := s.repo.ListNetworkZones(ctx)
	if err != nil {
		return err
	}
	for _, z := range zones {
		if len(z.Members) > 0 {
			_, err := s.SyncNPM(ctx, Actor{Username: "npm-sync"})
			return err
		}
	}
	return nil
}

// DNSResolver resolves a backend name through the system resolver, IPv4 first.
// It is the last resort for a proxy host that points at a name no known host,
// guest or container carries.
func DNSResolver() NameResolver {
	return func(ctx context.Context, name string) (netip.Addr, bool) {
		ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		addrs, err := net.DefaultResolver.LookupNetIP(ctx, "ip", name)
		if err != nil {
			return netip.Addr{}, false
		}
		for _, a := range addrs {
			if a = a.Unmap(); a.Is4() {
				return a, true
			}
		}
		return netip.Addr{}, false
	}
}
