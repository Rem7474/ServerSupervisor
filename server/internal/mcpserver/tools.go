package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/serversupervisor/server/internal/apperr"
	"github.com/serversupervisor/server/internal/hostscope"
	"github.com/serversupervisor/server/internal/models"
	"github.com/serversupervisor/server/internal/services/inventory"
	"github.com/serversupervisor/server/internal/services/oauth"
	"github.com/serversupervisor/server/internal/services/vulnwatch"
)

const (
	// maxChars bounds a result: a client cuts longer ones, without a cursor to
	// read the rest.
	maxChars = 40_000
	// maxUncovered bounds the list of hosts a search cannot speak for; the total
	// is always given.
	maxUncovered = 100
	// defaultSince is the period of list_changes when none is asked.
	defaultSince = 7 * 24 * time.Hour
)

// tools answers one caller. scope is viewer in the form the supervision uses.
type tools struct {
	Sources
	scopes []string
	inv    Inventory
	viewer inventory.Viewer
	scope  hostscope.Scope
	// writer signs what this caller writes.
	writer vulnwatch.Actor
}

func newTools(src Sources, p *oauth.Principal, ip string) *tools {
	scope := hostscope.Of(p.HostIDs...)
	if p.AllHosts {
		scope = hostscope.All()
	}
	return &tools{Sources: src, scopes: p.Scopes, inv: src.Inventory, viewer: inventory.Viewer{All: p.AllHosts, HostIDs: p.HostIDs}, scope: scope,
		writer: vulnwatch.Actor{Username: p.Username, IP: ip, Client: p.ClientName, GrantID: p.GrantID}}
}

type pageIn struct {
	Cursor string `json:"cursor,omitempty" jsonschema:"next_cursor of the previous page"`
	Limit  int    `json:"limit,omitempty" jsonschema:"rows per page, 50 by default, 200 at most"`
}

type listHostsIn struct {
	Status string `json:"status,omitempty" jsonschema:"only hosts in this state: current, incomplete, stale, silent or never"`
	pageIn
}

type hostInventoryIn struct {
	HostID string `json:"host_id" jsonschema:"id given by list_hosts"`
	Kind   string `json:"kind,omitempty" jsonschema:"only this kind: os, kernel, package, security_update, runtime, container or app"`
	pageIn
}

type searchIn struct {
	Name  string `json:"name" jsonschema:"component name, two characters at least, case ignored"`
	Match string `json:"match,omitempty" jsonschema:"contains (default), exact or prefix"`
	pageIn
}

type changesIn struct {
	Since  string `json:"since,omitempty" jsonschema:"date (2026-01-31) or RFC 3339 time; the last 7 days by default"`
	HostID string `json:"host_id,omitempty" jsonschema:"only this host, id given by list_hosts"`
	Kind   string `json:"kind,omitempty" jsonschema:"only this kind of component"`
	pageIn
}

// register declares the tools of the accepted scopes. The others do not exist
// for this caller.
func (t *tools) register(s *mcp.Server, scopes []string) {
	if canRecordChecks(scopes) {
		t.registerCheckWrite(s)
	}
	for _, scope := range scopes {
		switch scope {
		case oauth.ScopeInventory:
			t.registerInventory(s)
		case oauth.ScopeHosts:
			t.registerHosts(s)
		case oauth.ScopeContainers:
			t.registerContainers(s)
		case oauth.ScopeAlerts:
			t.registerAlerts(s)
		case oauth.ScopeUPS:
			t.registerUPS(s)
		case oauth.ScopeMonitoring:
			t.registerMonitoring(s)
		case oauth.ScopeProxmox:
			t.registerProxmox(s)
		case oauth.ScopeRepositories:
			t.registerRepositories(s)
		case oauth.ScopeVulnRead:
			t.registerWatch(s)
		case oauth.ScopeVulnWrite:
			t.registerWatchWrites(s)
		}
	}
}

func (t *tools) registerInventory(s *mcp.Server) {
	add(s, "list_hosts", "List hosts",
		"Machines of the inventory, for their installed versions, with distribution, running kernel, whether a reboot is required, number of pending security updates, state and date of the last reading. "+
			"status is current (all read recently), incomplete (something could not be read), stale (readings older than a day), silent (no contact for a day) or never. "+
			"null means unknown or not applicable; issues says which readings are missing.", t.listHosts)
	add(s, "get_host_inventory", "Host inventory",
		"Everything installed on one machine: state, date and source of each section, then packages, containers (image, tag, digest), runtimes and applications. "+
			"version is always the installed one; a security_update also gives available_version, not installed yet.", t.hostInventory)
	add(s, "search_component", "Search a component",
		"Find a package, container image, runtime or application on every machine, with its installed version. "+
			"A security_update is an update still pending: available_version is not installed. "+
			"hosts_not_covered lists machines where the component may be installed although it is not in the results. "+
			"A component is listed under the name it gives itself: the nginx of Nginx Proxy Manager is openresty (1.27.1.2 is built on nginx 1.27.1), so search openresty as well as nginx. "+
			"A container found by its image may have an unknown version: its tag is not a version.", t.search)
	add(s, "list_changes", "List changes",
		"Version changes detected between readings, newest first: added, removed, updated, unknown (no longer readable) or known (readable again). "+
			"For kind security_update the versions are those of the pending update: added means it became available, removed that it is no longer pending.", t.changes)
}

// add registers a read-only tool answering compact JSON.
func add[In any](s *mcp.Server, name, title, description string, h func(context.Context, In) (any, error)) {
	addTool(s, name, title, description+"\n"+untrusted, true, h)
}

// addWrite registers a tool that writes. Repeating a call changes nothing more,
// and nothing is ever deleted.
func addWrite[In any](s *mcp.Server, name, title, description string, h func(context.Context, In) (any, error)) {
	addTool(s, name, title, description+"\n"+untrustedWatch, false, h)
}

func addTool[In any](s *mcp.Server, name, title, description string, readOnly bool, h func(context.Context, In) (any, error)) {
	no := false
	mcp.AddTool(s, &mcp.Tool{
		Name: name, Title: title, Description: description,
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: readOnly, DestructiveHint: &no, OpenWorldHint: &no, IdempotentHint: true, Title: title},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in In) (*mcp.CallToolResult, any, error) {
		out, err := h(ctx, in)
		if err != nil {
			e := apperr.From(err)
			if e.HTTPStatus >= 500 {
				slog.ErrorContext(ctx, "mcp tool failed", slog.String("tool", name), slog.Any("err", err))
			}
			return nil, nil, errors.New(e.Message)
		}
		raw, err := encode(out)
		if err != nil {
			return nil, nil, errors.New("internal server error")
		}
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(raw)}}}, nil, nil
	})
}

func encode(v any) ([]byte, error) { return json.Marshal(v) }

// fit asks for smaller pages until the answer holds in maxChars, so that the
// cursor always continues where the page stops.
func fit(limit int, page func(limit int) (any, error)) (any, error) {
	limit = inventory.PageSize(limit)
	for {
		out, err := page(limit)
		if err != nil {
			return nil, err
		}
		raw, err := encode(out)
		if err != nil {
			return nil, err
		}
		if len(raw) <= maxChars || limit == 1 {
			return out, nil
		}
		limit = max(1, min(limit-1, limit*maxChars/len(raw)))
	}
}

// paginate cuts a list that is read whole. It is ordered by id, the cursor being
// the last id: an item that disappears or changes name between two pages makes
// none of the others skip.
func paginate[T any](items []T, in pageIn, id func(T) string, out func(page []T, next string) any) (any, error) {
	slices.SortFunc(items, func(a, b T) int { return strings.Compare(id(a), id(b)) })
	rest := items
	if in.Cursor != "" {
		i, found := slices.BinarySearchFunc(items, in.Cursor, func(v T, cursor string) int { return strings.Compare(id(v), cursor) })
		if found {
			i++
		}
		rest = items[i:]
	}
	return fit(in.Limit, func(limit int) (any, error) {
		if len(rest) > limit {
			return out(rest[:limit], id(rest[limit-1])), nil
		}
		return out(rest, ""), nil
	})
}

// --- Answers --------------------------------------------------------------

type host struct {
	ID              string   `json:"id"`
	Name            string   `json:"name"`
	Kind            string   `json:"kind"`
	Status          string   `json:"status"`
	Issues          []string `json:"issues,omitempty"`
	OS              *string  `json:"os"`
	Kernel          *string  `json:"kernel"`
	SharedKernel    bool     `json:"kernel_shared_with_its_host,omitempty"`
	RebootRequired  *bool    `json:"reboot_required"`
	SecurityUpdates *int     `json:"security_updates"`
	// The count may be lower than reality: some apt repositories cannot be relied on.
	SecurityUpdatesIncomplete bool       `json:"security_updates_incomplete,omitempty"`
	CollectedAt               *time.Time `json:"collected_at"`
	LastContactAt             *time.Time `json:"last_contact_at"`
}

func toHost(t models.InventoryTarget) host {
	h := host{
		ID: t.ID, Name: t.Name, Kind: t.Kind, Status: t.Status, OS: t.OS, Kernel: t.Kernel, SharedKernel: t.SharedKernel,
		RebootRequired: t.RebootRequired, SecurityUpdates: t.SecurityUpdates,
		SecurityUpdatesIncomplete: t.SecurityUpdatesIncomplete, CollectedAt: t.CollectedAt, LastContactAt: t.LastContactAt,
	}
	for _, i := range t.Issues {
		text := i.Section
		if i.Name != "" {
			text += "/" + i.Name
		}
		text += ": " + i.Problem
		if i.Reason != "" {
			text += " (" + i.Reason + ")"
		}
		h.Issues = append(h.Issues, text)
	}
	return h
}

type section struct {
	Name        string                         `json:"name"`
	Status      string                         `json:"status"`
	Reason      string                         `json:"reason,omitempty"`
	Source      string                         `json:"source"`
	CollectedAt time.Time                      `json:"collected_at"`
	Stale       bool                           `json:"stale,omitempty"`
	Components  int                            `json:"components"`
	Unknown     int                            `json:"unknown,omitempty"`
	Details     models.InventorySectionDetails `json:"details,omitzero"`
}

type component struct {
	Host             string     `json:"host,omitempty"`
	HostID           string     `json:"host_id,omitempty"`
	Kind             string     `json:"kind"`
	Container        string     `json:"container,omitempty"`
	Name             string     `json:"name"`
	Arch             string     `json:"arch,omitempty"`
	Version          *string    `json:"version"`
	UnknownReason    string     `json:"unknown_reason,omitempty"`
	AvailableVersion *string    `json:"available_version,omitempty"` // security_update only
	Image            string     `json:"image,omitempty"`
	Tag              string     `json:"tag,omitempty"`
	Digest           string     `json:"digest,omitempty"`
	LastKnownVersion *string    `json:"last_known_version,omitempty"`
	LastKnownAt      *time.Time `json:"last_known_at,omitempty"`
	Source           string     `json:"source"`
	CollectedAt      time.Time  `json:"collected_at"`
	Stale            bool       `json:"stale,omitempty"`
}

func (t *tools) components(items []models.InventoryComponent, withHost bool) []component {
	out := make([]component, len(items))
	for i, c := range items {
		out[i] = component{
			Kind: c.Kind, Container: c.Scope, Name: c.Name, Arch: c.Arch, Version: c.Version, UnknownReason: c.UnknownReason,
			Image: c.Image, Tag: c.Tag, Digest: c.Digest, LastKnownVersion: c.LastKnownVersion,
			LastKnownAt: c.LastKnownAt, Source: c.Source, CollectedAt: c.CollectedAt, Stale: t.inv.IsStale(c.CollectedAt),
		}
		// The inventory files a pending update under the version it brings.
		// "version" must always be what is installed.
		if c.Kind == models.InventoryKindSecurityUpdate {
			out[i].Version, out[i].AvailableVersion = nil, c.Version
			if c.InstalledVersion != "" {
				out[i].Version = &c.InstalledVersion
			}
		}
		if withHost {
			out[i].Host, out[i].HostID = c.TargetName, c.TargetID
		}
	}
	return out
}

// --- Tools ----------------------------------------------------------------

type hostsOut struct {
	Hosts      []host `json:"hosts"`
	Total      int    `json:"total"`
	NextCursor string `json:"next_cursor,omitempty"`
}

var statuses = []string{
	models.InventoryStatusCurrent, models.InventoryStatusIncomplete, models.InventoryStatusStale,
	models.InventoryStatusSilent, models.InventoryStatusNever,
}

func (t *tools) listHosts(ctx context.Context, in listHostsIn) (any, error) {
	if in.Status != "" && !slices.Contains(statuses, in.Status) {
		return nil, apperr.Validation("status must be one of " + strings.Join(statuses, ", "))
	}
	targets, err := t.inv.Targets(ctx, t.viewer)
	if err != nil {
		return nil, err
	}
	hosts := make([]host, 0, len(targets))
	for _, tg := range targets {
		if in.Status == "" || tg.Status == in.Status {
			hosts = append(hosts, toHost(tg))
		}
	}
	return paginate(hosts, in.pageIn, func(h host) string { return h.ID }, func(page []host, next string) any {
		return hostsOut{Hosts: page, Total: len(hosts), NextCursor: next}
	})
}

type hostInventoryOut struct {
	Host       host        `json:"host"`
	Sections   []section   `json:"sections,omitempty"` // first page only
	Components []component `json:"components"`
	NextCursor string      `json:"next_cursor,omitempty"`
}

func (t *tools) hostInventory(ctx context.Context, in hostInventoryIn) (any, error) {
	target, err := t.inv.Target(ctx, t.viewer, in.HostID)
	if err != nil {
		return nil, err
	}
	out := hostInventoryOut{Host: toHost(*target)}
	if in.Cursor == "" {
		for _, s := range target.Sections {
			out.Sections = append(out.Sections, section{
				Name: s.Name, Status: s.Status, Reason: s.Reason, Source: s.Source, CollectedAt: s.CollectedAt, Stale: t.inv.IsStale(s.CollectedAt),
				Components: s.Components, Unknown: s.Unknown, Details: s.Details,
			})
		}
	}
	return fit(in.Limit, func(limit int) (any, error) {
		page, err := t.inv.Components(ctx, t.viewer, inventory.ComponentQuery{TargetID: target.ID, Kind: in.Kind, Cursor: in.Cursor, Limit: limit})
		if err != nil {
			return nil, err
		}
		out.Components, out.NextCursor = t.components(page.Items, false), page.NextCursor
		return out, nil
	})
}

type uncoveredHost struct {
	Host   string `json:"host"`
	HostID string `json:"host_id"`
	Status string `json:"status"`
	Reason string `json:"reason"`
}

type searchOut struct {
	Components      []component     `json:"components"`
	NotCovered      []uncoveredHost `json:"hosts_not_covered"`
	NotCoveredTotal int             `json:"hosts_not_covered_total"`
	NextCursor      string          `json:"next_cursor,omitempty"`
}

func (t *tools) search(ctx context.Context, in searchIn) (any, error) {
	return fit(in.Limit, func(limit int) (any, error) {
		res, err := t.inv.Search(ctx, t.viewer, inventory.ComponentQuery{Name: in.Name, Match: in.Match, Cursor: in.Cursor, Limit: limit})
		if err != nil {
			return nil, err
		}
		out := searchOut{
			Components: t.components(res.Items, true), NextCursor: res.NextCursor,
			NotCovered: []uncoveredHost{}, NotCoveredTotal: len(res.Uncovered),
		}
		for _, u := range res.Uncovered[:min(len(res.Uncovered), maxUncovered)] {
			out.NotCovered = append(out.NotCovered, uncoveredHost{Host: u.Name, HostID: u.TargetID, Status: u.Status, Reason: u.Reason})
		}
		return out, nil
	})
}

type change struct {
	DetectedAt time.Time `json:"detected_at"`
	Host       string    `json:"host"`
	HostID     string    `json:"host_id"`
	Change     string    `json:"change"`
	Kind       string    `json:"kind"`
	Container  string    `json:"container,omitempty"`
	Name       string    `json:"name"`
	OldVersion *string   `json:"old_version"`
	NewVersion *string   `json:"new_version"`
	OldTag     string    `json:"old_tag,omitempty"`
	NewTag     string    `json:"new_tag,omitempty"`
	OldDigest  string    `json:"old_digest,omitempty"`
	NewDigest  string    `json:"new_digest,omitempty"`
	Reason     string    `json:"reason,omitempty"`
}

type changesOut struct {
	Since      time.Time `json:"since"`
	Changes    []change  `json:"changes"`
	NextCursor string    `json:"next_cursor,omitempty"`
}

func parseSince(s string, now time.Time) (time.Time, error) {
	if s == "" {
		return now.Add(-defaultSince).UTC().Truncate(time.Second), nil
	}
	for _, layout := range []string{time.RFC3339, time.DateOnly} {
		if at, err := time.Parse(layout, s); err == nil {
			return at, nil
		}
	}
	return time.Time{}, apperr.Validation("since must be a date (2026-01-31) or an RFC 3339 time")
}

func (t *tools) changes(ctx context.Context, in changesIn) (any, error) {
	since, err := parseSince(in.Since, time.Now())
	if err != nil {
		return nil, err
	}
	if in.HostID != "" { // an unknown host is an error, not "no change"
		if _, err := t.inv.Target(ctx, t.viewer, in.HostID); err != nil {
			return nil, err
		}
	}
	return fit(in.Limit, func(limit int) (any, error) {
		page, err := t.inv.Changes(ctx, t.viewer, inventory.ChangeQuery{TargetID: in.HostID, Kind: in.Kind, Since: since, Cursor: in.Cursor, Limit: limit})
		if err != nil {
			return nil, err
		}
		out := changesOut{Since: since, Changes: make([]change, len(page.Items)), NextCursor: page.NextCursor}
		for i, c := range page.Items {
			out.Changes[i] = change{
				DetectedAt: c.DetectedAt, Host: c.TargetName, HostID: c.TargetID, Change: c.Change, Kind: c.Kind, Container: c.Scope, Name: c.Name,
				OldVersion: c.OldVersion, NewVersion: c.NewVersion, OldTag: c.OldTag, NewTag: c.NewTag,
				OldDigest: c.OldDigest, NewDigest: c.NewDigest, Reason: c.Reason,
			}
		}
		return out, nil
	})
}
