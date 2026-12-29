// Package vulnwatch keeps the security watch: the vulnerabilities an MCP client
// records, its passes, and the exposure context the owner writes. Every text it
// receives is untrusted: it is bounded here and shown as plain text. Each change
// is written with its audit entry, or not at all.
package vulnwatch

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/serversupervisor/server/internal/apperr"
	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/models"
)

const (
	// maxItems bounds what a looping or hostile client can pile up. It also
	// keeps reading every line to apply the rules on them cheap.
	maxItems = 1000
	// maxRuns is the history shown, some four years of weekly passes.
	maxRuns = 200
)

// Results of a write.
const (
	Created   = "created"
	Updated   = "updated"
	Unchanged = "unchanged"
)

// dueDelays is how long each priority leaves to act; P3 has no deadline.
var dueDelays = map[string]time.Duration{
	models.VulnP0: 24 * time.Hour,
	models.VulnP1: 72 * time.Hour,
	models.VulnP2: 7 * 24 * time.Hour,
}

// Repository is the data-access port. *database.DB satisfies it structurally.
type Repository interface {
	InVulnTx(ctx context.Context, fn func(*database.VulnTx) error) error
	ListVulnItems(ctx context.Context, active bool) ([]database.VulnItem, error)
	ListVulnPulls(ctx context.Context, claudeOnly bool) (map[int64][]models.VulnPullRequest, error)
	ListVulnRuns(ctx context.Context, limit int) ([]database.VulnRunRow, error)
	GetVulnContext(ctx context.Context) (*models.VulnContext, error)
	EnsureHostInventoryTarget(ctx context.Context, hostID string) error
	GetInventoryTargetName(ctx context.Context, id string) (string, error)
}

// Service holds the security watch use-cases.
type Service struct {
	repo Repository
	now  func() time.Time
}

func NewService(repo Repository) *Service { return &Service{repo: repo, now: time.Now} }

// Actor is who writes. Client and GrantID name the MCP application and its
// authorization; both are empty for the web interface.
type Actor struct {
	Username, IP, Client, GrantID string
}

// MachineInput links a vulnerability to a machine of the inventory.
type MachineInput struct {
	HostID           string
	InstalledVersion string
}

// ItemInput is one write of a vulnerability. A nil field is not changed; an
// empty list of machines or sources removes them. Identifiers are only added.
type ItemInput struct {
	ID               *int64
	Identifiers      []string
	Product          *string
	Location         *string
	Priority         *string
	Status           *string
	StatusReason     *string
	InstalledVersion *string
	FixedVersion     *string
	Action           *string
	Sources          *[]string
	Machines         *[]MachineInput
	// PullRequests replaces the links among the pull requests visible by
	// Claude; the others are kept.
	PullRequests *[]int64
	// DistinctProduct confirms that an identifier known under another product
	// also affects this one.
	DistinctProduct bool
}

// UpsertResult says what a write did.
type UpsertResult struct {
	Result  string
	Changed []string
	Item    models.Vulnerability
}

// RunInput is one pass of the watch. UndetailedP3 counts the P3 that have no
// line of their own.
type RunInput struct {
	RunDate      string
	Verdict      string
	UndetailedP3 int
	NotVerified  []string
}

// RunResult says what recording a pass did.
type RunResult struct {
	Result string
	Run    models.VulnRun
}

// --- Reads ----------------------------------------------------------------

func closed(status string) bool {
	return status == models.VulnFixed || status == models.VulnNotAffected
}

// present adds what is derived from the stored row. It is the only definition
// of an accepted risk: the lists and the counts both come from it.
func present(v database.VulnItem, now time.Time) models.Vulnerability {
	out := v.Vulnerability
	if out.Decision != nil {
		d := *out.Decision
		// "P0" sorts before "P1": a smaller value is a higher priority.
		d.PriorityRaised = out.Priority < d.Priority
		// Both are YYYY-MM-DD, which sorts as dates do.
		d.ReviewDue = d.ReviewOn != nil && *d.ReviewOn < now.UTC().Format(time.DateOnly)
		out.Decision = &d
		out.Accepted = !closed(out.Status) && !d.PriorityRaised && !d.ReviewDue
	}
	if delay, ok := dueDelays[out.Priority]; ok && !closed(out.Status) && !out.Accepted {
		due := v.DueFrom.Add(delay)
		out.DueAt = &due
	}
	return out
}

// count counts the open and to be checked lines whose risk is not accepted.
func count(items []models.Vulnerability) models.VulnCounts {
	var c models.VulnCounts
	by := map[string]*int{models.VulnP0: &c.P0, models.VulnP1: &c.P1, models.VulnP2: &c.P2, models.VulnP3: &c.P3}
	for _, v := range items {
		if !closed(v.Status) && !v.Accepted {
			*by[v.Priority]++
		}
	}
	return c
}

func (s *Service) presentAll(items []database.VulnItem) []models.Vulnerability {
	now := s.now()
	out := make([]models.Vulnerability, len(items))
	for i, v := range items {
		out[i] = present(v, now)
	}
	return out
}

// List returns the vulnerabilities, or only the active ones: open or to be
// checked, without the accepted risks. The most urgent come first: by
// priority, then by due date.
func (s *Service) List(ctx context.Context, active bool) ([]models.Vulnerability, error) {
	items, err := s.repo.ListVulnItems(ctx, active)
	if err != nil {
		return nil, err
	}
	out := s.presentAll(items)
	if active {
		out = slices.DeleteFunc(out, func(v models.Vulnerability) bool { return v.Accepted })
	}
	slices.SortFunc(out, func(a, b models.Vulnerability) int {
		return cmp.Or(cmp.Compare(a.Priority, b.Priority), compareDue(a.DueAt, b.DueAt), cmp.Compare(a.ID, b.ID))
	})
	return out, nil
}

// Targets counts, for each machine of the inventory that has some, the lines
// List gives as active. A deleted machine has no page to show them on.
func (s *Service) Targets(ctx context.Context) ([]models.VulnTarget, error) {
	items, err := s.List(ctx, true)
	if err != nil {
		return nil, err
	}
	lines := map[string][]models.Vulnerability{}
	for _, v := range items {
		for _, m := range v.Machines {
			if m.HostID != nil {
				lines[*m.HostID] = append(lines[*m.HostID], v)
			}
		}
	}
	out := make([]models.VulnTarget, 0, len(lines))
	for _, id := range slices.Sorted(maps.Keys(lines)) {
		out = append(out, models.VulnTarget{ID: id, Counts: count(lines[id])})
	}
	return out, nil
}

// PullLinks returns, by line id, the pull requests linked to it; claudeOnly
// keeps those of the repositories visible by Claude.
func (s *Service) PullLinks(ctx context.Context, claudeOnly bool) (map[int64][]models.VulnPullRequest, error) {
	links, err := s.repo.ListVulnPulls(ctx, claudeOnly)
	if err != nil {
		return nil, err
	}
	for _, pulls := range links {
		for i := range pulls {
			pulls[i].HTMLURL = models.GitPullURL(pulls[i].Repository, pulls[i].Number)
		}
	}
	return links, nil
}

// ListWithPulls is List with every linked pull request, for the owner.
func (s *Service) ListWithPulls(ctx context.Context, active bool) ([]models.Vulnerability, error) {
	items, err := s.List(ctx, active)
	if err != nil {
		return nil, err
	}
	links, err := s.PullLinks(ctx, false)
	if err != nil {
		return nil, err
	}
	for i := range items {
		items[i].PullRequests = links[items[i].ID]
	}
	return items, nil
}

// Linked returns, by pull request id, the lines linked to it, the most urgent
// first.
func (s *Service) Linked(ctx context.Context) (map[int64][]models.GitLinkedVulnerability, error) {
	items, err := s.ListWithPulls(ctx, false)
	if err != nil {
		return nil, err
	}
	out := map[int64][]models.GitLinkedVulnerability{}
	for _, v := range items {
		for _, p := range v.PullRequests {
			out[p.ID] = append(out[p.ID], models.GitLinkedVulnerability{
				ID: v.ID, Product: v.Product, Identifiers: v.Identifiers, Priority: v.Priority, Status: v.Status, Accepted: v.Accepted,
			})
		}
	}
	return out, nil
}

// checkPulls refuses a link to a pull request the client cannot see; a hidden
// one answers like an unknown one.
func checkPulls(ctx context.Context, tx *database.VulnTx, ids *[]int64) error {
	if ids == nil {
		return nil
	}
	visible, err := tx.VisiblePulls(ctx, *ids)
	if err != nil {
		return err
	}
	for _, id := range *ids {
		if !slices.Contains(visible, id) {
			return invalid("unknown pull request %d: use an id given by list_pull_requests", id)
		}
	}
	return nil
}

// compareDue puts what has no due date last.
func compareDue(a, b *time.Time) int {
	switch {
	case a == nil && b == nil:
		return 0
	case a == nil:
		return 1
	case b == nil:
		return -1
	}
	return a.Compare(*b)
}

// Summary is the last pass with the current counts, and what was closed lately.
func (s *Service) Summary(ctx context.Context) (*models.VulnSummary, error) {
	items, err := s.repo.ListVulnItems(ctx, false)
	if err != nil {
		return nil, err
	}
	runs, err := s.repo.ListVulnRuns(ctx, 2)
	if err != nil {
		return nil, err
	}
	all := s.presentAll(items)
	out := &models.VulnSummary{Counts: count(all), RecentlyClosed: []models.Vulnerability{}}
	for _, v := range all {
		if v.Accepted {
			out.Accepted++
		}
		// Since the pass before the last one; everything when there is one pass.
		if v.ClosedAt != nil && (len(runs) == 1 || len(runs) > 1 && v.ClosedAt.After(runs[1].RecordedAt)) {
			out.RecentlyClosed = append(out.RecentlyClosed, v)
		}
	}
	slices.SortStableFunc(out.RecentlyClosed, func(a, b models.Vulnerability) int { return b.ClosedAt.Compare(*a.ClosedAt) })
	if len(runs) > 0 {
		out.LastRun = &runs[0].VulnRun
		out.Counts.P3 += runs[0].UndetailedP3
	}
	return out, nil
}

// Runs is the history of the passes, newest first.
func (s *Service) Runs(ctx context.Context) ([]models.VulnRun, error) {
	runs, err := s.repo.ListVulnRuns(ctx, maxRuns)
	if err != nil {
		return nil, err
	}
	out := make([]models.VulnRun, len(runs))
	for i, r := range runs {
		out[i] = r.VulnRun
	}
	return out, nil
}

// Context is what the owner wrote about exposure.
func (s *Service) Context(ctx context.Context) (*models.VulnContext, error) {
	return s.repo.GetVulnContext(ctx)
}

// --- Writes ---------------------------------------------------------------

// Upsert creates or updates one vulnerability. Without an id, it updates the
// line of the same product that holds one of the identifiers, so that writing
// the same pass again changes nothing.
func (s *Service) Upsert(ctx context.Context, by Actor, in ItemInput) (*UpsertResult, error) {
	if err := in.clean(); err != nil {
		return nil, err
	}
	if in.ID == nil && (in.Product == nil || len(in.Identifiers) == 0) {
		return nil, invalid("product and identifiers are required, or the id of an existing line")
	}
	machines, err := s.machines(ctx, in.Machines)
	if err != nil {
		return nil, err
	}

	var out *UpsertResult
	err = s.repo.InVulnTx(ctx, func(tx *database.VulnTx) error {
		now := s.now().UTC().Truncate(time.Microsecond)
		prev, known, err := find(ctx, tx, &in)
		if err != nil {
			return err
		}
		next := database.VulnItem{DueFrom: now}
		if prev != nil {
			next = *prev
		}
		in.apply(&next, prev == nil)
		added, err := newIdentifiers(&next, prev, in.Identifiers, known)
		if err != nil {
			return err
		}
		// A proof belongs to its closing: closing needs a new one, and reopening
		// does not keep the old one.
		if prev != nil && prev.Status != next.Status && (closed(prev.Status) || closed(next.Status)) && in.StatusReason == nil {
			next.StatusReason = ""
		}
		if closed(next.Status) && next.StatusReason == "" {
			return invalid("status_reason is required to set %s: give the version read and the date of the reading", next.Status)
		}
		if err := checkPulls(ctx, tx, in.PullRequests); err != nil {
			return err
		}

		if prev == nil {
			out, err = create(ctx, tx, by, &next, added, machines, in.PullRequests, now)
			return err
		}
		out, err = update(ctx, tx, by, *prev, &next, added, machines, in.Machines != nil, in.PullRequests, now)
		return err
	})
	return out, err
}

// machines resolves the ids, registering in the inventory a host that never
// sent one.
func (s *Service) machines(ctx context.Context, in *[]MachineInput) ([]database.VulnMachineRow, error) {
	if in == nil {
		return nil, nil
	}
	out := make([]database.VulnMachineRow, 0, len(*in))
	for _, m := range *in {
		// sql.ErrNoRows here only says that the id is not a host's: it may be a
		// Proxmox node or a standalone machine.
		if err := s.repo.EnsureHostInventoryTarget(ctx, m.HostID); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		name, err := s.repo.GetInventoryTargetName(ctx, m.HostID)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, invalid("unknown machine %q: use an id given by list_hosts", m.HostID)
		}
		if err != nil {
			return nil, err
		}
		out = append(out, database.VulnMachineRow{TargetID: m.HostID, Name: name, InstalledVersion: m.InstalledVersion})
	}
	return out, nil
}

// find gives the line a write is about, nil to create one, with where the
// identifiers are already known.
func find(ctx context.Context, tx *database.VulnTx, in *ItemInput) (*database.VulnItem, []database.VulnIdentifier, error) {
	if in.ID != nil {
		prev, err := tx.Item(ctx, *in.ID)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil, apperr.NotFound(fmt.Sprintf("no vulnerability with id %d", *in.ID))
		}
		if err != nil {
			return nil, nil, err
		}
		// A renamed product takes all its identifiers with it.
		all := in.Identifiers
		if in.Product != nil && productKey(*in.Product) != prev.ProductKey {
			all = append(slices.Clone(all), prev.Identifiers...)
		}
		known, err := tx.Identifiers(ctx, all)
		return prev, known, err
	}

	known, err := tx.Identifiers(ctx, in.Identifiers)
	if err != nil {
		return nil, nil, err
	}
	key := productKey(*in.Product)
	var same, elsewhere []string
	var match int64
	for _, k := range known {
		if k.ProductKey != key {
			elsewhere = appendOnce(elsewhere, fmt.Sprintf("%s: id %d (%s)", k.Identifier, k.ItemID, k.Product))
		} else {
			match = k.ItemID
			same = appendOnce(same, fmt.Sprint(k.ItemID))
		}
	}
	switch {
	case len(same) > 1:
		return nil, nil, apperr.Conflict("several lines of this product hold these identifiers (ids " + strings.Join(same, ", ") +
			"): call again with the id of the one to update")
	case len(same) == 1:
		prev, err := tx.Item(ctx, match)
		return prev, known, err
	case len(elsewhere) > 0 && !in.DistinctProduct:
		return nil, nil, apperr.Conflict("already known under another product: " + strings.Join(elsewhere, ", ") +
			". To update that line, call again with its id; if this is really another product, call again with distinct_product true")
	}
	return nil, known, nil
}

func appendOnce(list []string, s string) []string {
	if slices.Contains(list, s) {
		return list
	}
	return append(list, s)
}

// apply copies the given fields. Without an id the product only designates the
// line, so another spelling of it renames nothing.
func (in *ItemInput) apply(v *database.VulnItem, creating bool) {
	if in.Product != nil && (creating || in.ID != nil) {
		v.Product, v.ProductKey = *in.Product, productKey(*in.Product)
	}
	for _, f := range []struct{ to, from *string }{
		{&v.Location, in.Location}, {&v.Priority, in.Priority}, {&v.Status, in.Status}, {&v.StatusReason, in.StatusReason},
		{&v.InstalledVersion, in.InstalledVersion}, {&v.FixedVersion, in.FixedVersion}, {&v.Action, in.Action},
	} {
		if f.from != nil {
			*f.to = *f.from
		}
	}
	if in.Sources != nil {
		v.Sources = append([]string{}, *in.Sources...)
	}
}

// newIdentifiers returns those the line does not hold yet, after checking that
// no other line of its product does.
func newIdentifiers(next, prev *database.VulnItem, given []string, known []database.VulnIdentifier) ([]string, error) {
	for _, k := range known {
		if k.ProductKey == next.ProductKey && (prev == nil || k.ItemID != prev.ID) {
			return nil, apperr.Conflict(fmt.Sprintf("%s already belongs to line %d of this product: update that one, or leave the identifier out", k.Identifier, k.ItemID))
		}
	}
	var added []string
	for _, id := range given {
		if prev == nil || !slices.Contains(prev.Identifiers, id) {
			added = append(added, id)
		}
	}
	return added, nil
}

func create(ctx context.Context, tx *database.VulnTx, by Actor, v *database.VulnItem, identifiers []string,
	machines []database.VulnMachineRow, pulls *[]int64, now time.Time) (*UpsertResult, error) {
	if v.Priority == "" || v.Status == "" {
		return nil, invalid("priority and status are required to create a vulnerability")
	}
	n, err := tx.CountItems(ctx)
	if err != nil {
		return nil, err
	}
	if n >= maxItems {
		return nil, apperr.Conflict(fmt.Sprintf("the watch already holds %d vulnerabilities, the most it keeps", maxItems))
	}
	if v.Sources == nil {
		v.Sources = []string{}
	}
	v.FirstSeenAt, v.UpdatedAt, v.LastCheckedAt = now, now, now
	if closed(v.Status) {
		v.ClosedAt = &now
	}
	if v.ID, err = tx.InsertItem(ctx, v); err != nil {
		return nil, err
	}
	if err := tx.AddIdentifiers(ctx, v.ID, v.ProductKey, identifiers); err != nil {
		return nil, err
	}
	if err := tx.ReplaceMachines(ctx, v.ID, machines); err != nil {
		return nil, err
	}
	details := fmt.Sprintf("item=%d product=%q identifiers=%q priority=%q status=%q", v.ID, short(v.Product),
		short(strings.Join(identifiers, " ")), v.Priority, v.Status)
	if pulls != nil && len(*pulls) > 0 {
		if err := tx.ReplacePulls(ctx, v.ID, *pulls); err != nil {
			return nil, err
		}
		details += fmt.Sprintf(" pull_requests=%d", len(*pulls))
	}
	if v.StatusReason != "" {
		details += fmt.Sprintf(" status_reason=%q", short(v.StatusReason))
	}
	return finish(ctx, tx, by, v.ID, now, "vulnwatch_item_create", details, &UpsertResult{Result: Created, Changed: []string{}})
}

func update(ctx context.Context, tx *database.VulnTx, by Actor, prev database.VulnItem, next *database.VulnItem, added []string,
	machines []database.VulnMachineRow, replaceMachines bool, pulls *[]int64, now time.Time) (*UpsertResult, error) {
	changed, details := []string{}, fmt.Sprintf("item=%d product=%q", prev.ID, short(prev.Product))
	for _, f := range []struct{ name, before, after string }{
		{"product", prev.Product, next.Product}, {"location", prev.Location, next.Location}, {"priority", prev.Priority, next.Priority},
		{"status", prev.Status, next.Status}, {"status_reason", prev.StatusReason, next.StatusReason},
		{"installed_version", prev.InstalledVersion, next.InstalledVersion}, {"fixed_version", prev.FixedVersion, next.FixedVersion},
	} {
		if f.before != f.after {
			changed = append(changed, f.name)
			details += fmt.Sprintf(" %s=%q->%q", f.name, short(f.before), short(f.after))
		}
	}
	// The long ones are named only.
	if prev.Action != next.Action {
		changed = append(changed, "action")
		details += " action=changed"
	}
	if !slices.Equal(prev.Sources, next.Sources) {
		changed = append(changed, "sources")
		details += " sources=changed"
	}
	if len(added) > 0 {
		changed = append(changed, "identifiers")
		details += fmt.Sprintf(" identifiers_added=%q", short(strings.Join(added, " ")))
	}
	machinesChanged := replaceMachines && !sameMachines(prev.Machines, machines)
	if machinesChanged {
		changed = append(changed, "machines")
		details += fmt.Sprintf(" machines=%d->%d", len(prev.Machines), len(machines))
	}
	pullsChanged := false
	if pulls != nil {
		before, err := tx.LinkedPulls(ctx, prev.ID)
		if err != nil {
			return nil, err
		}
		slices.Sort(before)
		if pullsChanged = !slices.Equal(before, *pulls); pullsChanged {
			changed = append(changed, "pull_requests")
			details += fmt.Sprintf(" pull_requests=%d->%d", len(before), len(*pulls))
		}
	}

	if len(changed) == 0 {
		if err := tx.TouchItem(ctx, prev.ID, now); err != nil {
			return nil, err
		}
		prev.LastCheckedAt = now
		return &UpsertResult{Result: Unchanged, Changed: changed, Item: present(prev, now)}, nil
	}

	next.UpdatedAt, next.LastCheckedAt = now, now
	reopened := closed(prev.Status) && !closed(next.Status)
	// "P0" sorts before "P1": a smaller value is a higher priority.
	if reopened || next.Priority < prev.Priority {
		next.DueFrom = now
	}
	switch {
	case !closed(next.Status):
		next.ClosedAt = nil
	case !closed(prev.Status):
		next.ClosedAt = &now
	}
	if err := tx.UpdateItem(ctx, next); err != nil {
		return nil, err
	}
	if len(added) > 0 {
		if err := tx.AddIdentifiers(ctx, next.ID, next.ProductKey, added); err != nil {
			return nil, err
		}
	}
	if machinesChanged {
		if err := tx.ReplaceMachines(ctx, next.ID, machines); err != nil {
			return nil, err
		}
	}
	if pullsChanged {
		if err := tx.ReplacePulls(ctx, next.ID, *pulls); err != nil {
			return nil, err
		}
	}
	return finish(ctx, tx, by, next.ID, now, "vulnwatch_item_update", details, &UpsertResult{Result: Updated, Changed: changed})
}

// finish files the audit entry and reads the line back.
func finish(ctx context.Context, tx *database.VulnTx, by Actor, id int64, now time.Time, action, details string, out *UpsertResult) (*UpsertResult, error) {
	if err := audit(ctx, tx, by, action, details); err != nil {
		return nil, err
	}
	v, err := tx.Item(ctx, id)
	if err != nil {
		return nil, err
	}
	out.Item = present(*v, now)
	return out, nil
}

func sameMachines(stored []models.VulnMachine, given []database.VulnMachineRow) bool {
	if len(stored) != len(given) {
		return false
	}
	versions := make(map[string]string, len(given))
	for _, m := range given {
		versions[m.TargetID] = m.InstalledVersion
	}
	for _, m := range stored {
		if m.HostID == nil {
			return false
		}
		if v, ok := versions[*m.HostID]; !ok || v != m.InstalledVersion {
			return false
		}
	}
	return true
}

// RecordRun stores the pass of a day, replacing an earlier one of that day. The
// counts are computed here, from the lines as they are now.
func (s *Service) RecordRun(ctx context.Context, by Actor, in RunInput) (*RunResult, error) {
	now := s.now().UTC().Truncate(time.Microsecond)
	day, err := time.Parse(time.DateOnly, in.RunDate)
	if err != nil {
		return nil, invalid("run_date must be a date, like 2026-01-31")
	}
	// One day ahead: the client may be east of this server.
	today := now.Truncate(24 * time.Hour)
	if day.After(today.AddDate(0, 0, 1)) || day.Before(today.AddDate(0, 0, -7)) {
		return nil, invalid("run_date cannot be in the future nor more than 7 days old")
	}
	if err := cleanLine("verdict", &in.Verdict, maxVerdict); err != nil {
		return nil, err
	}
	if in.Verdict == "" {
		return nil, invalid("verdict is required")
	}
	if in.UndetailedP3 < 0 || in.UndetailedP3 > maxUndetailed {
		return nil, invalid("undetailed_p3 must be between 0 and %d", maxUndetailed)
	}
	if len(in.NotVerified) > maxNotVerified {
		return nil, invalid("%d entries of not_verified at most", maxNotVerified)
	}
	notVerified := make([]string, len(in.NotVerified))
	for i, v := range in.NotVerified {
		if err := cleanLine("not_verified", &v, maxNotVerifiedL); err != nil {
			return nil, err
		}
		if v == "" {
			return nil, invalid("an entry of not_verified is empty")
		}
		notVerified[i] = v
	}

	var out *RunResult
	err = s.repo.InVulnTx(ctx, func(tx *database.VulnTx) error {
		items, err := tx.ActiveItems(ctx)
		if err != nil {
			return err
		}
		counts := count(s.presentAll(items))
		counts.P3 += in.UndetailedP3
		next := database.VulnRunRow{UndetailedP3: in.UndetailedP3, VulnRun: models.VulnRun{
			RunDate: in.RunDate, Verdict: in.Verdict, NotVerified: notVerified, Counts: counts, RecordedAt: now, RecordedBy: by.Username,
		}}
		action, result := "vulnwatch_run_create", Created
		prev, err := tx.Run(ctx, in.RunDate)
		switch {
		case errors.Is(err, sql.ErrNoRows):
		case err != nil:
			return err
		case prev.Verdict == next.Verdict && prev.Counts == next.Counts && prev.UndetailedP3 == next.UndetailedP3 &&
			slices.Equal(prev.NotVerified, next.NotVerified):
			out = &RunResult{Result: Unchanged, Run: prev.VulnRun}
			return nil
		default:
			action, result = "vulnwatch_run_update", Updated
		}
		if err := tx.SaveRun(ctx, &next); err != nil {
			return err
		}
		out = &RunResult{Result: result, Run: next.VulnRun}
		return audit(ctx, tx, by, action, fmt.Sprintf("run_date=%s verdict=%q p0=%d p1=%d p2=%d p3=%d not_verified=%d",
			in.RunDate, short(in.Verdict), counts.P0, counts.P1, counts.P2, counts.P3, len(notVerified)))
	})
	return out, err
}

// SetContext replaces the context, unless someone else did since it was read.
func (s *Service) SetContext(ctx context.Context, by Actor, in models.VulnContextUpdate) (*models.VulnContext, error) {
	body := cleanBlock(in.Body)
	if err := checkText("context", body, maxContext, "\n\t"); err != nil {
		return nil, apperr.Validation(err.Error()).I18n(apperr.CodeVulnWatchContextInvalid, nil)
	}
	var out *models.VulnContext
	err := s.repo.InVulnTx(ctx, func(tx *database.VulnTx) error {
		prev, err := tx.Context(ctx)
		if err != nil {
			return err
		}
		if prev.Version != in.Version {
			return apperr.Conflict("the context was changed since it was read").I18n(apperr.CodeVulnWatchContextConflict, nil)
		}
		if prev.Body == body {
			out = prev
			return nil
		}
		now := s.now().UTC().Truncate(time.Microsecond)
		out = &models.VulnContext{Body: body, Version: prev.Version + 1, UpdatedAt: &now, UpdatedBy: by.Username}
		if err := tx.SaveContext(ctx, out); err != nil {
			return err
		}
		// Its content stays out of the audit log: it maps what is exposed.
		return audit(ctx, tx, by, "vulnwatch_context_update", fmt.Sprintf("version=%d length=%d->%d",
			out.Version, utf8.RuneCountInString(prev.Body), utf8.RuneCountInString(body)))
	})
	return out, err
}

func audit(ctx context.Context, tx *database.VulnTx, by Actor, action, details string) error {
	if by.Client != "" {
		details += fmt.Sprintf(" via=%q grant=%s", short(by.Client), by.GrantID)
	}
	return tx.Audit(ctx, by.Username, action, by.IP, details)
}

// short cuts a value for the audit log, where it is then quoted.
func short(s string) string {
	const limit = 80
	if utf8.RuneCountInString(s) <= limit {
		return s
	}
	return string([]rune(s)[:limit]) + "…"
}
