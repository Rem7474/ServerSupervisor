// Package netpolicy is the application layer of the network policy: zones,
// their members, and the flows declared between them. It states intent and
// stores it; it never writes to a firewall.
package netpolicy

import (
	"context"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/serversupervisor/server/internal/apperr"
	"github.com/serversupervisor/server/internal/database"
)

// Repository is the data-access port. *database.DB satisfies it structurally.
type Repository interface {
	ListNetworkZones(ctx context.Context) ([]database.NetworkZone, error)
	GetNetworkZoneByKey(ctx context.Context, key string) (*database.NetworkZone, error)
	CreateNetworkZone(ctx context.Context, z database.NetworkZone) (string, error)
	UpdateNetworkZone(ctx context.Context, z database.NetworkZone) (bool, error)
	CountFlowRulesForZoneKey(ctx context.Context, key string) (int, error)
	DeleteNetworkZone(ctx context.Context, id string) (bool, error)
	AddNetworkZoneMember(ctx context.Context, zoneID, kind, ref string) (string, error)
	DeleteNetworkZoneMember(ctx context.Context, zoneID, memberID string) (bool, error)
	ListNetworkFlowRules(ctx context.Context) ([]database.NetworkFlowRule, error)
	GetNetworkFlowRule(ctx context.Context, id string) (*database.NetworkFlowRule, error)
	CreateNetworkFlowRule(ctx context.Context, f database.NetworkFlowRule) (string, error)
	UpdateNetworkFlowRule(ctx context.Context, f database.NetworkFlowRule) (bool, error)
	DeleteNetworkFlowRule(ctx context.Context, id string) (bool, error)
	CreateAuditLog(ctx context.Context, username, action, hostID, ipAddress, details, status string) (int64, error)
}

// Actor identifies who made a change, for the audit trail.
type Actor struct {
	Username string
	ClientIP string
}

// Service holds the network policy use-cases.
type Service struct {
	repo Repository
	now  func() time.Time

	npm      NPMRepository
	resolve  NameResolver
	guests   GuestLister
	grace    time.Duration
	npmState npmState

	compliance ComplianceRepository
}

// NewService builds the service.
func NewService(repo Repository) *Service { return &Service{repo: repo, now: time.Now} }

var (
	zoneKeyRe  = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,31}$`)
	colorRe    = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
	uuidRe     = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
	validKinds = map[string]bool{"zone": true, "host": true, "proxmox_guest": true, "cidr": true, "ip": true}
	validProto = map[string]bool{"tcp": true, "udp": true, "icmp": true, "any": true}
	// Flow origins an operator may set by hand; "npm" is reserved for the
	// automatic source and "learned" for the learning mode.
	manualOrigins = map[string]bool{"manual": true, "imported": true}
)

func (s *Service) audit(ctx context.Context, a Actor, action, details string, err error) {
	status := "success"
	if err != nil {
		status = "failed"
	}
	_, _ = s.repo.CreateAuditLog(ctx, a.Username, action, "", a.ClientIP, details, status)
}

// ===== Zones =====

// Overview is the whole declared policy.
type Overview struct {
	Zones []database.NetworkZone     `json:"zones"`
	Flows []database.NetworkFlowRule `json:"flows"`
}

// Overview returns every zone with its members and every declared flow.
func (s *Service) Overview(ctx context.Context) (*Overview, error) {
	zones, err := s.repo.ListNetworkZones(ctx)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	flows, err := s.repo.ListNetworkFlowRules(ctx)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	return &Overview{Zones: zones, Flows: flows}, nil
}

// ZoneInput is the editable part of a zone.
type ZoneInput struct {
	Key         string `json:"key"`
	Label       string `json:"label"`
	Description string `json:"description"`
	Color       string `json:"color"`
	NPMAllowed  bool   `json:"npm_allowed"`
	Sort        int    `json:"sort"`
}

func (in ZoneInput) validate(withKey bool) error {
	if withKey && !zoneKeyRe.MatchString(in.Key) {
		return apperr.Validation("zone key must be lowercase letters, digits, - or _ (max 32)")
	}
	if strings.TrimSpace(in.Label) == "" {
		return apperr.Validation("zone label is required")
	}
	if in.Color != "" && !colorRe.MatchString(in.Color) {
		return apperr.Validation("zone color must be #rrggbb")
	}
	return nil
}

func zoneFromInput(in ZoneInput) database.NetworkZone {
	color := in.Color
	if color == "" {
		color = "#6c757d"
	}
	return database.NetworkZone{Key: in.Key, Label: strings.TrimSpace(in.Label), Description: strings.TrimSpace(in.Description),
		Color: color, NPMAllowed: in.NPMAllowed, Sort: in.Sort}
}

// CreateZone adds a zone.
func (s *Service) CreateZone(ctx context.Context, a Actor, in ZoneInput) (*database.NetworkZone, error) {
	if err := in.validate(true); err != nil {
		return nil, err
	}
	if existing, err := s.repo.GetNetworkZoneByKey(ctx, in.Key); err != nil {
		return nil, apperr.Internal(err)
	} else if existing != nil {
		return nil, apperr.Conflict("a zone with this key already exists")
	}
	z := zoneFromInput(in)
	id, err := s.repo.CreateNetworkZone(ctx, z)
	s.audit(ctx, a, "network_policy_zone_create", in.Key, err)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	z.ID, z.Members = id, []database.NetworkZoneMember{}
	return &z, nil
}

// UpdateZone edits a zone's label, colour, NPM flag and order. The key never
// changes: flow rules refer to it.
func (s *Service) UpdateZone(ctx context.Context, a Actor, key string, in ZoneInput) (*database.NetworkZone, error) {
	if err := in.validate(false); err != nil {
		return nil, err
	}
	cur, err := s.repo.GetNetworkZoneByKey(ctx, key)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	if cur == nil {
		return nil, apperr.NotFound("zone not found")
	}
	in.Key = cur.Key
	z := zoneFromInput(in)
	z.ID = cur.ID
	_, err = s.repo.UpdateNetworkZone(ctx, z)
	s.audit(ctx, a, "network_policy_zone_update", key, err)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	return &z, nil
}

// DeleteZone removes a zone that no flow rule names.
func (s *Service) DeleteZone(ctx context.Context, a Actor, key string) error {
	cur, err := s.repo.GetNetworkZoneByKey(ctx, key)
	if err != nil {
		return apperr.Internal(err)
	}
	if cur == nil {
		return apperr.NotFound("zone not found")
	}
	n, err := s.repo.CountFlowRulesForZoneKey(ctx, key)
	if err != nil {
		return apperr.Internal(err)
	}
	if n > 0 {
		return apperr.Conflict("zone is used by flow rules; remove or edit them first")
	}
	_, err = s.repo.DeleteNetworkZone(ctx, cur.ID)
	s.audit(ctx, a, "network_policy_zone_delete", key, err)
	if err != nil {
		return apperr.Internal(err)
	}
	return nil
}

// validateEndpoint checks a flow source/destination or a zone member. Zones
// must exist; addresses and prefixes must parse; hosts and guests are ids.
func (s *Service) validateEndpoint(ctx context.Context, kind, ref string, allowZone bool) error {
	switch {
	case kind == "zone" && allowZone:
		z, err := s.repo.GetNetworkZoneByKey(ctx, ref)
		if err != nil {
			return apperr.Internal(err)
		}
		if z == nil {
			return apperr.Validation("unknown zone: " + ref)
		}
	case kind == "host" || kind == "proxmox_guest":
		if !uuidRe.MatchString(ref) {
			return apperr.Validation(kind + " reference must be an id")
		}
	case kind == "cidr":
		if _, err := netip.ParsePrefix(ref); err != nil {
			return apperr.Validation("invalid CIDR: " + ref)
		}
	case kind == "ip":
		if _, err := netip.ParseAddr(ref); err != nil {
			return apperr.Validation("invalid IP address: " + ref)
		}
	default:
		return apperr.Validation("invalid endpoint kind: " + kind)
	}
	return nil
}

// MemberInput attaches something to a zone.
type MemberInput struct {
	Kind string `json:"kind"`
	Ref  string `json:"ref"`
}

// AddMember attaches a host, guest, CIDR or IP to a zone.
func (s *Service) AddMember(ctx context.Context, a Actor, zoneKey string, in MemberInput) (*database.NetworkZoneMember, error) {
	z, err := s.repo.GetNetworkZoneByKey(ctx, zoneKey)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	if z == nil {
		return nil, apperr.NotFound("zone not found")
	}
	in.Ref = strings.TrimSpace(in.Ref)
	if in.Kind == "zone" {
		return nil, apperr.Validation("a zone cannot contain a zone")
	}
	if err := s.validateEndpoint(ctx, in.Kind, in.Ref, false); err != nil {
		return nil, err
	}
	id, err := s.repo.AddNetworkZoneMember(ctx, z.ID, in.Kind, in.Ref)
	s.audit(ctx, a, "network_policy_member_add", zoneKey+" "+in.Kind+":"+in.Ref, err)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	return &database.NetworkZoneMember{ID: id, ZoneID: z.ID, Kind: in.Kind, Ref: in.Ref}, nil
}

// RemoveMember detaches a member.
func (s *Service) RemoveMember(ctx context.Context, a Actor, zoneKey, memberID string) error {
	z, err := s.repo.GetNetworkZoneByKey(ctx, zoneKey)
	if err != nil {
		return apperr.Internal(err)
	}
	if z == nil {
		return apperr.NotFound("zone not found")
	}
	ok, err := s.repo.DeleteNetworkZoneMember(ctx, z.ID, memberID)
	s.audit(ctx, a, "network_policy_member_remove", zoneKey+" "+memberID, err)
	if err != nil {
		return apperr.Internal(err)
	}
	if !ok {
		return apperr.NotFound("member not found")
	}
	return nil
}

// ===== Flows =====

// FlowInput is the editable part of a flow rule.
type FlowInput struct {
	SrcKind   string     `json:"src_kind"`
	SrcRef    string     `json:"src_ref"`
	DstKind   string     `json:"dst_kind"`
	DstRef    string     `json:"dst_ref"`
	Proto     string     `json:"proto"`
	Ports     string     `json:"ports"`
	Reason    string     `json:"reason"`
	Owner     string     `json:"owner"`
	Enabled   *bool      `json:"enabled"`
	ExpiresAt *time.Time `json:"expires_at"`
	Origin    string     `json:"origin"`
}

// NormalizePorts validates a port list ("80", "80,443", "8000:8100") and returns
// it without spaces. Empty is returned as is: the caller decides whether the
// protocol needs ports.
func NormalizePorts(p string) (string, error) {
	p = strings.ReplaceAll(strings.TrimSpace(p), " ", "")
	if p == "" {
		return "", nil
	}
	for _, part := range strings.Split(p, ",") {
		lo, hi, isRange := strings.Cut(part, ":")
		l, err := strconv.Atoi(lo)
		if err != nil || l < 1 || l > 65535 {
			return "", apperr.Validation("invalid port: " + part)
		}
		if isRange {
			h, err := strconv.Atoi(hi)
			if err != nil || h < l || h > 65535 {
				return "", apperr.Validation("invalid port range: " + part)
			}
		}
	}
	return p, nil
}

func (s *Service) buildFlow(ctx context.Context, in FlowInput) (database.NetworkFlowRule, error) {
	f := database.NetworkFlowRule{
		SrcKind: in.SrcKind, SrcRef: strings.TrimSpace(in.SrcRef),
		DstKind: in.DstKind, DstRef: strings.TrimSpace(in.DstRef),
		Proto: strings.ToLower(in.Proto), Reason: strings.TrimSpace(in.Reason), Owner: strings.TrimSpace(in.Owner),
		Enabled: true, Status: "active", Origin: "manual", ExpiresAt: in.ExpiresAt,
	}
	if in.Enabled != nil {
		f.Enabled = *in.Enabled
	}
	if in.Origin != "" {
		f.Origin = in.Origin
	}
	// The reason is the point of the matrix: a flow nobody can explain is the
	// flow that should not exist.
	if f.Reason == "" {
		return f, apperr.Validation("a reason is required: say why this flow exists")
	}
	if !validKinds[f.SrcKind] || !validKinds[f.DstKind] {
		return f, apperr.Validation("invalid endpoint kind")
	}
	if !validProto[f.Proto] {
		return f, apperr.Validation("proto must be tcp, udp, icmp or any")
	}
	if err := s.validateEndpoint(ctx, f.SrcKind, f.SrcRef, true); err != nil {
		return f, err
	}
	if err := s.validateEndpoint(ctx, f.DstKind, f.DstRef, true); err != nil {
		return f, err
	}
	ports, err := NormalizePorts(in.Ports)
	if err != nil {
		return f, err
	}
	switch f.Proto {
	case "tcp", "udp":
		if ports == "" {
			return f, apperr.Validation("ports are required for tcp and udp: an open-ended flow is not a policy")
		}
	default:
		if ports != "" {
			return f, apperr.Validation("ports only apply to tcp and udp")
		}
	}
	f.Ports = ports
	if f.ExpiresAt != nil && !f.ExpiresAt.After(s.now()) {
		return f, apperr.Validation("expires_at must be in the future")
	}
	return f, nil
}

// CreateFlow declares a flow. Origins "npm" and "learned" belong to automatic
// sources and cannot be set through this path.
func (s *Service) CreateFlow(ctx context.Context, a Actor, in FlowInput) (*database.NetworkFlowRule, error) {
	if in.Origin != "" && !manualOrigins[in.Origin] {
		return nil, apperr.Validation("origin must be manual or imported")
	}
	f, err := s.buildFlow(ctx, in)
	if err != nil {
		return nil, err
	}
	f.CreatedBy = a.Username
	id, err := s.repo.CreateNetworkFlowRule(ctx, f)
	s.audit(ctx, a, "network_policy_flow_create", describe(f), err)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	return s.repo.GetNetworkFlowRule(ctx, id)
}

// UpdateFlow edits a flow. The origin is fixed at creation.
func (s *Service) UpdateFlow(ctx context.Context, a Actor, id string, in FlowInput) (*database.NetworkFlowRule, error) {
	cur, err := s.repo.GetNetworkFlowRule(ctx, id)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	if cur == nil {
		return nil, apperr.NotFound("flow not found")
	}
	in.Origin = ""
	f, err := s.buildFlow(ctx, in)
	if err != nil {
		return nil, err
	}
	f.ID, f.Origin, f.Status = cur.ID, cur.Origin, cur.Status
	_, err = s.repo.UpdateNetworkFlowRule(ctx, f)
	s.audit(ctx, a, "network_policy_flow_update", describe(f), err)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	return s.repo.GetNetworkFlowRule(ctx, id)
}

// ApproveFlow turns a pending flow (proposed by an automatic source) into
// declared policy.
func (s *Service) ApproveFlow(ctx context.Context, a Actor, id string) (*database.NetworkFlowRule, error) {
	cur, err := s.repo.GetNetworkFlowRule(ctx, id)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	if cur == nil {
		return nil, apperr.NotFound("flow not found")
	}
	if cur.Status != "pending" {
		return nil, apperr.Conflict("flow is not pending approval")
	}
	cur.Status, cur.Enabled = "active", true
	_, err = s.repo.UpdateNetworkFlowRule(ctx, *cur)
	s.audit(ctx, a, "network_policy_flow_approve", describe(*cur), err)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	return s.repo.GetNetworkFlowRule(ctx, id)
}

// DeleteFlow removes a flow.
func (s *Service) DeleteFlow(ctx context.Context, a Actor, id string) error {
	cur, err := s.repo.GetNetworkFlowRule(ctx, id)
	if err != nil {
		return apperr.Internal(err)
	}
	if cur == nil {
		return apperr.NotFound("flow not found")
	}
	_, err = s.repo.DeleteNetworkFlowRule(ctx, id)
	s.audit(ctx, a, "network_policy_flow_delete", describe(*cur), err)
	if err != nil {
		return apperr.Internal(err)
	}
	return nil
}

func describe(f database.NetworkFlowRule) string {
	d := f.SrcKind + ":" + f.SrcRef + " -> " + f.DstKind + ":" + f.DstRef + " " + f.Proto
	if f.Ports != "" {
		d += "/" + f.Ports
	}
	return d + " (" + f.Reason + ")"
}

// ===== Seed =====

// SeedProposal is a flow proposed from the reference matrix. It is returned
// for review and stored only when the operator imports it.
type SeedProposal struct {
	Key string `json:"key"`
	FlowInput
}

// SeedProposals lists the generic flows of the reference matrix, expressed at
// zone level so they hold on any installation. Flows that name a specific
// machine (the proxy to each backend, the supervisor to the hypervisor) depend
// on the install and are declared after the zones are filled in.
func (s *Service) SeedProposals() []SeedProposal {
	p := func(key, src, dst, proto, ports, reason string) SeedProposal {
		return SeedProposal{Key: key, FlowInput: FlowInput{SrcKind: "zone", SrcRef: src, DstKind: "zone", DstRef: dst,
			Proto: proto, Ports: ports, Reason: reason, Origin: "imported"}}
	}
	return []SeedProposal{
		p("publish", "external", "dmz", "tcp", "80,443", "Publication de services via le reverse proxy"),
		p("agent-apps", "apps", "admin", "tcp", "8080", "Rapports des agents vers la supervision"),
		p("agent-dmz", "dmz", "admin", "tcp", "8080", "Rapports des agents vers la supervision"),
		p("agent-iot", "iot", "admin", "tcp", "8080", "Rapports des agents vers la supervision"),
		p("updates-apps", "apps", "external", "tcp", "80,443", "Mises à jour et registres de conteneurs"),
		p("updates-dmz", "dmz", "external", "tcp", "80,443", "Mises à jour et registres de conteneurs"),
		p("updates-admin", "admin", "external", "tcp", "80,443", "Mises à jour, registres et sauvegarde hors site"),
		p("sandbox-out", "sandbox", "external", "tcp", "443", "API et dépôts de code; aucune sortie vers le réseau local"),
	}
}

// ImportSeed stores the chosen proposals by key. Proposals already present
// (same endpoints, protocol and ports) are skipped so an import can be repeated.
func (s *Service) ImportSeed(ctx context.Context, a Actor, keys []string) ([]database.NetworkFlowRule, error) {
	if len(keys) == 0 {
		return nil, apperr.Validation("select at least one proposal")
	}
	byKey := map[string]SeedProposal{}
	for _, p := range s.SeedProposals() {
		byKey[p.Key] = p
	}
	existing, err := s.repo.ListNetworkFlowRules(ctx)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	have := map[string]bool{}
	for _, f := range existing {
		have[flowIdentity(f)] = true
	}
	out := []database.NetworkFlowRule{}
	for _, k := range keys {
		p, ok := byKey[k]
		if !ok {
			return nil, apperr.Validation("unknown proposal: " + k)
		}
		f, err := s.buildFlow(ctx, p.FlowInput)
		if err != nil {
			return nil, err
		}
		if have[flowIdentity(f)] {
			continue
		}
		f.CreatedBy = a.Username
		id, err := s.repo.CreateNetworkFlowRule(ctx, f)
		s.audit(ctx, a, "network_policy_flow_create", describe(f), err)
		if err != nil {
			return nil, apperr.Internal(err)
		}
		have[flowIdentity(f)] = true
		created, err := s.repo.GetNetworkFlowRule(ctx, id)
		if err != nil || created == nil {
			return nil, apperr.Internal(err)
		}
		out = append(out, *created)
	}
	return out, nil
}

func flowIdentity(f database.NetworkFlowRule) string {
	return strings.Join([]string{f.SrcKind, f.SrcRef, f.DstKind, f.DstRef, f.Proto, f.Ports}, "|")
}
