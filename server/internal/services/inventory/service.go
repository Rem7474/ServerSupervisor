// Package inventory records which versions are installed where. Agents push
// their readings (or the Proxmox poller supplies a node's packages); the
// service validates them, keeps the history of changes and serves the web pages
// and the MCP tools. A value that could not be read is "unknown": it is never
// guessed, and an older reading is only shown as such, with its date.
package inventory

import (
	"context"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/serversupervisor/server/internal/apperr"
	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/events"
	"github.com/serversupervisor/server/internal/models"
	"github.com/serversupervisor/server/internal/opaquetoken"
)

const (
	// TokenPrefix marks an inventory token, so it cannot be mistaken for a
	// session, an API key or an OAuth token.
	TokenPrefix = "ssi_"

	// staleAfter and silentAfter leave room for a few missed readings (one
	// every six hours).
	staleAfter  = 24 * time.Hour
	silentAfter = 24 * time.Hour

	// ChangeRetention is how long the history of changes is kept.
	ChangeRetention = 400 * 24 * time.Hour

	DefaultPageSize = 50
	MaxPageSize     = 200
)

// Repository is the data-access port. *database.DB satisfies it structurally.
type Repository interface {
	EnsureHostInventoryTarget(ctx context.Context, hostID string) error
	CreateStandaloneInventoryTarget(ctx context.Context, id, name, createdBy string) error
	DeleteStandaloneInventoryTarget(ctx context.Context, id string) (bool, error)
	EnsureProxmoxInventoryTarget(ctx context.Context, id, nodeID, name string) error
	GetInventoryAgent(ctx context.Context, targetID string) (*models.InventoryAgent, error)
	ListInventoryAgents(ctx context.Context) ([]models.InventoryAgent, error)
	ReplaceInventoryToken(ctx context.Context, targetID, prefix, hash, createdBy string) error
	RevokeInventoryToken(ctx context.Context, targetID string, blockEnroll bool) (bool, error)
	GetInventoryTokenForAuth(ctx context.Context, prefix string) (id int64, targetID, hash string, err error)
	TouchInventoryToken(ctx context.Context, id int64, ip string) error
	ApplyInventorySection(ctx context.Context, targetID, agentVersion string, s models.InventorySectionReport, now time.Time, diff database.InventoryDiffFunc) (bool, error)
	ListInventoryTargets(ctx context.Context, hostIDs []string) ([]models.InventoryTarget, error)
	ListInventorySections(ctx context.Context, hostIDs []string, targetID string) (map[string][]models.InventorySection, error)
	ListInventoryComponents(ctx context.Context, f database.InventoryFilter) ([]models.InventoryComponent, error)
	ListImageReleases(ctx context.Context, digests []string) ([]models.ImageRelease, error)
	ListInventoryChanges(ctx context.Context, f database.InventoryChangeFilter) ([]models.InventoryChange, error)
	GetAptRepositoryHealthAll(ctx context.Context) (map[string]*models.AptRepositoryReport, error)
	CreateAuditLog(ctx context.Context, username, action, hostID, ipAddress, details, status string) (int64, error)
}

// Service holds the inventory use-cases.
type Service struct {
	repo Repository
	bus  *events.Bus
	now  func() time.Time
}

func NewService(repo Repository, bus *events.Bus) *Service {
	return &Service{repo: repo, bus: bus, now: time.Now}
}

func targetNotFound() error {
	return apperr.NotFound("inventory not found").I18n(apperr.CodeInventoryTargetNotFound, nil)
}

// --- Tokens ---------------------------------------------------------------

// Actor is who performs an administrative action.
type Actor struct {
	Username string
	IP       string
}

// auditHost returns the id to file an audit entry under: only supervised hosts
// exist in the audit log's host reference.
func auditHost(a *models.InventoryAgent) string {
	if a.Kind == models.InventoryTargetHost {
		return a.TargetID
	}
	return ""
}

func (s *Service) issue(ctx context.Context, a *models.InventoryAgent, by Actor, action string) (*models.InventoryTokenCreated, error) {
	token, lookup := opaquetoken.Generate(TokenPrefix)
	if err := s.repo.ReplaceInventoryToken(ctx, a.TargetID, lookup, opaquetoken.Hash(token), by.Username); err != nil {
		return nil, err
	}
	_, _ = s.repo.CreateAuditLog(ctx, by.Username, action, auditHost(a), by.IP, fmt.Sprintf("target=%q prefix=%s", a.Name, lookup), "success")
	return &models.InventoryTokenCreated{TargetID: a.TargetID, Token: token}, nil
}

func (s *Service) agent(ctx context.Context, targetID string) (*models.InventoryAgent, error) {
	a, err := s.repo.GetInventoryAgent(ctx, targetID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, targetNotFound()
	}
	return a, err
}

// Enroll hands a supervised host its own inventory token, in exchange for the
// agent key it already authenticates with. It replaces the previous token, so
// an agent that lost its state recovers by itself, unless an administrator
// revoked its access.
func (s *Service) Enroll(ctx context.Context, hostID, ip string) (*models.InventoryTokenCreated, error) {
	if err := s.repo.EnsureHostInventoryTarget(ctx, hostID); err != nil {
		return nil, err
	}
	a, err := s.agent(ctx, hostID)
	if err != nil {
		return nil, err
	}
	if a.EnrollBlocked {
		return nil, apperr.Forbidden("inventory access revoked by an administrator").I18n(apperr.CodeInventoryEnrollBlocked, nil)
	}
	return s.issue(ctx, a, Actor{Username: "agent", IP: ip}, "inventory_token_enroll")
}

// CreateStandalone registers a machine that only sends its inventory.
func (s *Service) CreateStandalone(ctx context.Context, name string, by Actor) (*models.InventoryTokenCreated, error) {
	name = strings.TrimSpace(name)
	if name == "" || checkText("name", name, 100) != nil {
		return nil, apperr.Validation("invalid name").I18n(apperr.CodeInventoryNameInvalid, nil)
	}
	id := uuid.NewString()
	if err := s.repo.CreateStandaloneInventoryTarget(ctx, id, name, by.Username); err != nil {
		return nil, err
	}
	return s.issue(ctx, &models.InventoryAgent{TargetID: id, Kind: models.InventoryTargetStandalone, Name: name}, by, "inventory_token_create")
}

// RenewToken issues a new token for an existing machine and lifts a previous
// revocation. The old token stops working at once.
func (s *Service) RenewToken(ctx context.Context, targetID string, by Actor) (*models.InventoryTokenCreated, error) {
	a, err := s.pushAgent(ctx, targetID)
	if err != nil {
		return nil, err
	}
	return s.issue(ctx, a, by, "inventory_token_create")
}

// pushAgent returns the enrolment of a target that pushes its inventory; a host
// that never did is registered on the way.
func (s *Service) pushAgent(ctx context.Context, targetID string) (*models.InventoryAgent, error) {
	a, err := s.agent(ctx, targetID)
	if err != nil {
		if e := s.repo.EnsureHostInventoryTarget(ctx, targetID); e != nil {
			return nil, err
		}
		a, err = s.agent(ctx, targetID)
	}
	if err == nil && a.Kind == models.InventoryTargetProxmox {
		return nil, targetNotFound()
	}
	return a, err
}

// RevokeToken cuts a machine's access and stops its agent from fetching a new
// token. What it already sent stays, and ages visibly.
func (s *Service) RevokeToken(ctx context.Context, targetID string, by Actor) error {
	a, err := s.pushAgent(ctx, targetID)
	if err != nil {
		return err
	}
	if _, err := s.repo.RevokeInventoryToken(ctx, targetID, true); err != nil {
		return err
	}
	_, _ = s.repo.CreateAuditLog(ctx, by.Username, "inventory_token_revoke", auditHost(a), by.IP, fmt.Sprintf("target=%q prefix=%s", a.Name, a.TokenPrefix), "success")
	return nil
}

// DeleteStandalone removes a standalone machine with its inventory and history.
func (s *Service) DeleteStandalone(ctx context.Context, targetID string, by Actor) error {
	a, err := s.agent(ctx, targetID)
	if err != nil {
		return err
	}
	deleted, err := s.repo.DeleteStandaloneInventoryTarget(ctx, targetID)
	if err != nil {
		return err
	}
	if !deleted {
		return targetNotFound()
	}
	_, _ = s.repo.CreateAuditLog(ctx, by.Username, "inventory_target_delete", "", by.IP, fmt.Sprintf("target=%q", a.Name), "success")
	return nil
}

// Agents lists the enrolment state of every machine that can push.
func (s *Service) Agents(ctx context.Context) ([]models.InventoryAgent, error) {
	return s.repo.ListInventoryAgents(ctx)
}

// Authenticate resolves an inventory token to the only target it may write.
func (s *Service) Authenticate(ctx context.Context, token, ip string) (string, error) {
	denied := apperr.Unauthorized("invalid inventory token").I18n(apperr.CodeInvalidToken, nil)
	lookup, ok := opaquetoken.Parse(TokenPrefix, token)
	if !ok {
		return "", denied
	}
	id, targetID, hash, err := s.repo.GetInventoryTokenForAuth(ctx, lookup)
	if errors.Is(err, sql.ErrNoRows) {
		return "", denied
	}
	if err != nil {
		return "", err
	}
	if !opaquetoken.Matches(token, hash) {
		return "", denied
	}
	return targetID, s.repo.TouchInventoryToken(ctx, id, ip)
}

// --- Ingestion ------------------------------------------------------------

// Ingest validates and stores the report of the target its token belongs to.
func (s *Service) Ingest(ctx context.Context, targetID string, r *models.InventoryReport) error {
	now := s.now()
	if err := Validate(r, now); err != nil {
		return err
	}
	changed := false
	for _, sec := range r.Sections {
		c, err := s.repo.ApplyInventorySection(ctx, targetID, r.AgentVersion, sec, now, Diff)
		if err != nil {
			return fmt.Errorf("store inventory section %s: %w", sec.Name, err)
		}
		changed = changed || c
	}
	if changed {
		s.bus.Publish(events.TopicInventory)
	}
	return nil
}

// ProxmoxTargetID is the inventory id of a Proxmox node.
func ProxmoxTargetID(nodeID string) string { return "pve:" + nodeID }

// IngestProxmoxNode stores what the Proxmox API says about a node.
func (s *Service) IngestProxmoxNode(ctx context.Context, nodeID, nodeName string, sections []models.InventorySectionReport) error {
	id := ProxmoxTargetID(nodeID)
	if err := s.repo.EnsureProxmoxInventoryTarget(ctx, id, nodeID, nodeName); err != nil {
		return err
	}
	return s.Ingest(ctx, id, &models.InventoryReport{Schema: schemaVersion, Sections: sections})
}

// --- Reads ----------------------------------------------------------------

// Viewer limits reads to what an account may see. With a list of hosts, targets
// that are not supervised hosts (Proxmox nodes, standalone machines) are hidden.
type Viewer struct {
	All     bool
	HostIDs []string
}

func (v Viewer) hostIDs() []string {
	if v.All {
		return nil
	}
	if v.HostIDs == nil {
		return []string{}
	}
	return v.HostIDs
}

// expectedSections are those whose absence makes a target incomplete.
func expectedSections(kind string) []string {
	if kind == models.InventoryTargetProxmox {
		return []string{models.InventorySectionKernel, models.InventorySectionPackages}
	}
	return []string{
		models.InventorySectionOS, models.InventorySectionKernel, models.InventorySectionReboot,
		models.InventorySectionSecurityUpdates, models.InventorySectionPackages,
		models.InventorySectionDocker, models.InventorySectionContainers, models.InventorySectionApps,
	}
}

// evaluate derives the state of a target from its sections.
func evaluate(t *models.InventoryTarget, sections []models.InventorySection, now time.Time) {
	t.Issues = []models.InventoryIssue{}
	t.CollectedAt = nil
	byName := make(map[string]models.InventorySection, len(sections))
	stale, incomplete := false, false
	for _, sec := range sections {
		byName[sec.Name] = sec
		at := sec.CollectedAt
		if t.CollectedAt == nil || at.Before(*t.CollectedAt) {
			t.CollectedAt = &at
		}
		if t.Kind == models.InventoryTargetProxmox && (t.LastContactAt == nil || sec.ReceivedAt.After(*t.LastContactAt)) {
			received := sec.ReceivedAt
			t.LastContactAt = &received
		}
		if sec.Status == models.InventoryUnknown {
			incomplete = true
			t.Issues = append(t.Issues, models.InventoryIssue{Section: sec.Name, Problem: "unknown", Reason: sec.Reason})
		} else if sec.Name == models.InventorySectionApps && sec.Unknown > 0 {
			incomplete = true
			t.Issues = append(t.Issues, models.InventoryIssue{Section: sec.Name, Problem: "unknown"})
		}
		if now.Sub(sec.CollectedAt) > staleAfter {
			stale = true
			t.Issues = append(t.Issues, models.InventoryIssue{Section: sec.Name, Problem: "stale"})
		}
	}
	if len(sections) > 0 {
		for _, name := range expectedSections(t.Kind) {
			if _, ok := byName[name]; !ok {
				incomplete = true
				t.Issues = append(t.Issues, models.InventoryIssue{Section: name, Problem: "missing"})
			}
		}
	}
	if sec, ok := byName[models.InventorySectionReboot]; ok && sec.Status == models.InventoryOK {
		t.RebootRequired = sec.Details.RebootRequired
	}
	if sec, ok := byName[models.InventorySectionSecurityUpdates]; ok && sec.Status == models.InventoryOK {
		n := sec.Components
		t.SecurityUpdates = &n
	}
	if sec, ok := byName[models.InventorySectionPackages]; ok && sec.Status == models.InventoryOK {
		t.Packages = sec.Components
	}
	if sec, ok := byName[models.InventorySectionContainers]; ok && sec.Status == models.InventoryOK {
		t.Containers = sec.Components
	}
	t.SharedKernel = byName[models.InventorySectionKernel].Details.SharedKernel

	switch {
	case len(sections) == 0:
		t.Status = models.InventoryStatusNever
	case t.LastContactAt == nil || now.Sub(*t.LastContactAt) > silentAfter:
		t.Status = models.InventoryStatusSilent
	case stale:
		t.Status = models.InventoryStatusStale
	case incomplete:
		t.Status = models.InventoryStatusIncomplete
	default:
		t.Status = models.InventoryStatusCurrent
	}
}

// markUnreliableUpdates says that the security update count of a host cannot be
// complete while some of its apt repositories cannot be relied on. Only a
// supervised host says anything about its repositories.
func markUnreliableUpdates(t *models.InventoryTarget, repositories *models.AptRepositoryReport) {
	if t.Kind != models.InventoryTargetHost || repositories == nil || len(repositories.Problems) == 0 {
		return
	}
	t.SecurityUpdatesIncomplete = true
	t.Issues = append(t.Issues, models.InventoryIssue{Section: models.InventorySectionSecurityUpdates, Problem: "unreliable_repositories"})
	if t.Status == models.InventoryStatusCurrent {
		t.Status = models.InventoryStatusIncomplete
	}
}

// Targets returns the overview of every visible target.
func (s *Service) Targets(ctx context.Context, v Viewer) ([]models.InventoryTarget, error) {
	targets, err := s.repo.ListInventoryTargets(ctx, v.hostIDs())
	if err != nil {
		return nil, err
	}
	sections, err := s.repo.ListInventorySections(ctx, v.hostIDs(), "")
	if err != nil {
		return nil, err
	}
	repositories, err := s.repo.GetAptRepositoryHealthAll(ctx)
	if err != nil {
		return nil, err
	}
	now := s.now()
	for i := range targets {
		evaluate(&targets[i], sections[targets[i].ID], now)
		markUnreliableUpdates(&targets[i], repositories[targets[i].ID])
	}
	return targets, nil
}

// Target returns one target with its sections. A target the viewer may not see
// answers like one that does not exist.
func (s *Service) Target(ctx context.Context, v Viewer, id string) (*models.InventoryTarget, error) {
	targets, err := s.repo.ListInventoryTargets(ctx, v.hostIDs())
	if err != nil {
		return nil, err
	}
	for i := range targets {
		t := &targets[i]
		if t.ID != id {
			continue
		}
		sections, err := s.repo.ListInventorySections(ctx, v.hostIDs(), id)
		if err != nil {
			return nil, err
		}
		repositories, err := s.repo.GetAptRepositoryHealthAll(ctx)
		if err != nil {
			return nil, err
		}
		evaluate(t, sections[id], s.now())
		markUnreliableUpdates(t, repositories[id])
		t.Sections = sections[id]
		if t.Sections == nil {
			t.Sections = []models.InventorySection{}
		}
		if err := s.countUnknownContainers(ctx, v, id, t.Sections); err != nil {
			return nil, err
		}
		return t, nil
	}
	return nil, targetNotFound()
}

// IsStale tells whether a reading is too old to be presented as current.
func (s *Service) IsStale(collectedAt time.Time) bool { return s.now().Sub(collectedAt) > staleAfter }

// PageSize clamps a requested page size.
func PageSize(n int) int {
	if n <= 0 {
		return DefaultPageSize
	}
	return min(n, MaxPageSize)
}

const cursorSep = "\x1f"

func encodeCursor(parts ...string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(strings.Join(parts, cursorSep)))
}

func decodeCursor(cursor string, n int) ([]string, error) {
	raw, err := base64.RawURLEncoding.DecodeString(cursor)
	parts := strings.Split(string(raw), cursorSep)
	if err != nil || len(parts) != n || len(raw) > 1024 {
		return nil, apperr.Validation("invalid cursor").I18n(apperr.CodeInventoryCursorInvalid, nil)
	}
	return parts, nil
}

func cursorID(s string) (int64, error) {
	id, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return 0, apperr.Validation("invalid cursor").I18n(apperr.CodeInventoryCursorInvalid, nil)
	}
	return id, nil
}

func validKind(kind string) error {
	if kind == "" {
		return nil
	}
	for _, kinds := range sectionKinds {
		for _, k := range kinds {
			if k == kind {
				return nil
			}
		}
	}
	return apperr.Validation("invalid component kind").I18n(apperr.CodeInventoryKindInvalid, nil)
}

// ComponentQuery selects components.
type ComponentQuery struct {
	TargetID string
	Kind     string
	Name     string
	Match    string // exact | prefix | contains
	Cursor   string
	Limit    int
}

// Components returns one page of components, ordered by kind then name.
func (s *Service) Components(ctx context.Context, v Viewer, q ComponentQuery) (*models.InventoryPage, error) {
	if err := validKind(q.Kind); err != nil {
		return nil, err
	}
	limit := PageSize(q.Limit)
	f := database.InventoryFilter{
		HostIDs: v.hostIDs(), TargetID: q.TargetID, Kind: q.Kind, Name: strings.ToLower(strings.TrimSpace(q.Name)), Match: q.Match, Limit: limit + 1,
	}
	switch q.Match {
	case "exact", "prefix", "contains":
	case "":
		f.Match = "contains"
	default:
		return nil, apperr.Validation("match must be exact, prefix or contains").I18n(apperr.CodeInventoryMatchInvalid, nil)
	}
	if q.Cursor != "" {
		parts, err := decodeCursor(q.Cursor, 3)
		if err != nil {
			return nil, err
		}
		if f.AfterID, err = cursorID(parts[2]); err != nil {
			return nil, err
		}
		f.AfterKind, f.AfterName = parts[0], parts[1]
	}
	items, err := s.repo.ListInventoryComponents(ctx, f)
	if err != nil {
		return nil, err
	}
	if err := s.applyImageReleases(ctx, items); err != nil {
		return nil, err
	}
	page := &models.InventoryPage{Items: items}
	if len(items) > limit {
		page.Items = items[:limit]
		last := page.Items[limit-1]
		page.NextCursor = encodeCursor(last.Kind, last.Name, strconv.FormatInt(last.ID, 10))
	}
	return page, nil
}

// Search looks a component up by name everywhere, and says where its absence
// cannot be concluded.
func (s *Service) Search(ctx context.Context, v Viewer, q ComponentQuery) (*models.InventorySearchResult, error) {
	q.TargetID = ""
	if len([]rune(strings.TrimSpace(q.Name))) < 2 {
		return nil, apperr.Validation("at least two characters are needed").I18n(apperr.CodeInventorySearchTooShort, nil)
	}
	page, err := s.Components(ctx, v, q)
	if err != nil {
		return nil, err
	}
	targets, err := s.Targets(ctx, v)
	if err != nil {
		return nil, err
	}
	res := &models.InventorySearchResult{Items: page.Items, NextCursor: page.NextCursor, Uncovered: []models.InventoryUncovered{}}
	for _, t := range targets {
		if reason := uncovered(t); reason != "" {
			res.Uncovered = append(res.Uncovered, models.InventoryUncovered{TargetID: t.ID, Name: t.Name, Status: t.Status, Reason: reason})
		}
	}
	return res, nil
}

// uncovered explains why "not found" cannot be read as "not installed".
func uncovered(t models.InventoryTarget) string {
	switch t.Status {
	case models.InventoryStatusCurrent:
		return ""
	case models.InventoryStatusNever:
		return "no reading received"
	}
	var parts []string
	for _, i := range t.Issues {
		if i.Section == models.InventorySectionReboot || i.Section == models.InventorySectionSecurityUpdates {
			continue
		}
		parts = append(parts, i.Section+": "+i.Problem)
	}
	if len(parts) == 0 && t.Status == models.InventoryStatusSilent {
		return "no contact"
	}
	return strings.Join(parts, ", ")
}

// ChangeQuery selects history entries.
type ChangeQuery struct {
	TargetID string
	Kind     string
	Since    time.Time
	Cursor   string
	Limit    int
}

// Changes returns one page of the history, newest first.
func (s *Service) Changes(ctx context.Context, v Viewer, q ChangeQuery) (*models.InventoryChangePage, error) {
	if q.Kind != kindSection {
		if err := validKind(q.Kind); err != nil {
			return nil, err
		}
	}
	limit := PageSize(q.Limit)
	f := database.InventoryChangeFilter{HostIDs: v.hostIDs(), TargetID: q.TargetID, Kind: q.Kind, Since: q.Since, Limit: limit + 1}
	if q.Cursor != "" {
		parts, err := decodeCursor(q.Cursor, 1)
		if err != nil {
			return nil, err
		}
		if f.BeforeID, err = cursorID(parts[0]); err != nil {
			return nil, err
		}
	}
	items, err := s.repo.ListInventoryChanges(ctx, f)
	if err != nil {
		return nil, err
	}
	page := &models.InventoryChangePage{Items: items}
	if len(items) > limit {
		page.Items = items[:limit]
		page.NextCursor = encodeCursor(strconv.FormatInt(page.Items[limit-1].ID, 10))
	}
	return page, nil
}
