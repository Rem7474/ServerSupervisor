package vulnwatch

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/serversupervisor/server/internal/apperr"
	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/models"
	"github.com/serversupervisor/server/internal/testutil"
)

type bench struct {
	t   *testing.T
	ctx context.Context
	db  *database.DB
	svc *Service
	now time.Time
}

func newBench(t *testing.T) *bench {
	db := testutil.NewPostgresDB(t)
	b := &bench{t: t, ctx: t.Context(), db: db, svc: NewService(db), now: time.Date(2026, 3, 10, 12, 0, 0, 0, time.UTC)}
	b.svc.now = func() time.Time { return b.now }
	for _, id := range []string{"web", "db"} {
		if err := db.RegisterHost(b.ctx, &models.Host{ID: id, Name: id + "-01", IPAddress: "10.0.0.1", APIKey: id}); err != nil {
			t.Fatal(err)
		}
	}
	return b
}

var mcp = Actor{Username: "remy", IP: "192.0.2.1", Client: "Claude", GrantID: "g1"}

func (b *bench) upsert(in ItemInput) *UpsertResult {
	b.t.Helper()
	out, err := b.svc.Upsert(b.ctx, mcp, in)
	if err != nil {
		b.t.Fatal(err)
	}
	return out
}

func (b *bench) refused(in ItemInput, status int, says string) {
	b.t.Helper()
	_, err := b.svc.Upsert(b.ctx, mcp, in)
	if err == nil || apperr.From(err).HTTPStatus != status || !strings.Contains(err.Error(), says) {
		b.t.Errorf("want %d with %q, got %v", status, says, err)
	}
}

// dump is every row of the watch, for comparing two states.
func (b *bench) dump() string {
	b.t.Helper()
	var out string
	err := b.db.QueryRow(b.ctx, `SELECT concat_ws('|',
		(SELECT jsonb_agg(to_jsonb(i) - 'last_checked_at' ORDER BY id) FROM vulnwatch_items i),
		(SELECT jsonb_agg(to_jsonb(n) ORDER BY product_key, identifier) FROM vulnwatch_identifiers n),
		(SELECT jsonb_agg(to_jsonb(m) ORDER BY id) FROM vulnwatch_item_targets m),
		(SELECT jsonb_agg(to_jsonb(r) ORDER BY run_date) FROM vulnwatch_runs r),
		(SELECT jsonb_agg(to_jsonb(c)) FROM vulnwatch_context c),
		(SELECT COUNT(*) FROM audit_logs))`).Scan(&out)
	if err != nil {
		b.t.Fatal(err)
	}
	return out
}

func (b *bench) audits() []string {
	b.t.Helper()
	logs, err := b.db.GetAuditLogs(b.ctx, 100, 0, database.AuditLogFilter{Category: models.AuditCategorySecurity})
	if err != nil {
		b.t.Fatal(err)
	}
	out := make([]string, len(logs))
	for i, l := range logs {
		out[len(logs)-1-i] = l.Action + " " + l.Username + " " + l.Details
	}
	return out
}

func nextjs() ItemInput {
	return ItemInput{
		Identifiers: []string{"GHSA-aaaa", "CVE-2026-1"}, Product: ptr("Next.js"), Priority: ptr("P2"), Status: ptr("open"),
		Location: ptr("example.org"), InstalledVersion: ptr("16.4.6"), FixedVersion: ptr("16.5.2"),
		Action: ptr("Update the site."), Sources: ptr([]string{"https://example.org/advisory"}),
		Machines: ptr([]MachineInput{{HostID: "web", InstalledVersion: "16.4.6"}, {HostID: "db"}}),
	}
}

// Replaying a whole pass changes no row and no audit entry.
func TestReplayingAPassChangesNothing(t *testing.T) {
	b := newBench(t)
	pass := func() []string {
		t.Helper()
		first := b.upsert(nextjs())
		second := b.upsert(ItemInput{Identifiers: []string{"PSA-1"}, Product: ptr("Proxmox Backup Server"), Priority: ptr("P1"), Status: ptr("to_check")})
		run, err := b.svc.RecordRun(b.ctx, mcp, RunInput{RunDate: "2026-03-10", Verdict: "One P1 to check.", UndetailedP3: 4, NotVerified: []string{"Home Assistant"}})
		if err != nil {
			t.Fatal(err)
		}
		return []string{first.Result, second.Result, run.Result}
	}
	if got := pass(); !slices.Equal(got, []string{Created, Created, Created}) {
		t.Fatalf("first pass: %v", got)
	}
	before := b.dump()
	b.now = b.now.Add(time.Hour)
	// Another spelling of the product and of an identifier designates the same line.
	again := nextjs()
	again.Product, again.Identifiers = ptr("next.JS"), []string{"ghsa-aaaa"}
	if got := b.upsert(again); got.Result != Unchanged || len(got.Changed) != 0 || got.Item.Product != "Next.js" {
		t.Errorf("other spelling: %+v", got)
	}
	if got := pass(); !slices.Equal(got, []string{Unchanged, Unchanged, Unchanged}) {
		t.Errorf("second pass: %v", got)
	}
	if after := b.dump(); after != before {
		t.Errorf("rows changed:\n%s\n%s", before, after)
	}
	items, err := b.svc.List(b.ctx, true)
	if err != nil || len(items) != 2 || !items[0].LastCheckedAt.Equal(b.now) || !items[0].UpdatedAt.Equal(b.now.Add(-time.Hour)) {
		t.Errorf("an unchanged write only moves last_checked_at: %+v, %v", items, err)
	}
}

func TestAbsentFieldsStayAndAliasesAreAdded(t *testing.T) {
	b := newBench(t)
	id := b.upsert(nextjs()).Item.ID

	got := b.upsert(ItemInput{Identifiers: []string{"CVE-2026-1", "GHSA-bbbb"}, Product: ptr("Next.js")})
	v := got.Item
	if got.Result != Updated || !slices.Equal(got.Changed, []string{"identifiers"}) || v.ID != id ||
		!slices.Equal(v.Identifiers, []string{"CVE-2026-1", "GHSA-AAAA", "GHSA-BBBB"}) {
		t.Fatalf("alias: %+v", got)
	}
	if v.Location != "example.org" || v.Action != "Update the site." || len(v.Sources) != 1 || len(v.Machines) != 2 ||
		v.Machines[0].Name != "web-01" || v.Machines[0].Kind != "host" || v.Machines[0].InstalledVersion != "16.4.6" {
		t.Errorf("absent fields: %+v", v)
	}

	got = b.upsert(ItemInput{ID: &id, Machines: ptr([]MachineInput{}), Sources: ptr([]string{}), Location: ptr("")})
	if !slices.Equal(got.Changed, []string{"location", "sources", "machines"}) || len(got.Item.Machines) != 0 || len(got.Item.Sources) != 0 {
		t.Errorf("empty values: %+v", got)
	}
	raw, _ := json.Marshal(got.Item)
	if !strings.Contains(string(raw), `"machines":[]`) || !strings.Contains(string(raw), `"sources":[]`) {
		t.Errorf("lists must not be null: %s", raw)
	}
}

func TestIdentifierConflicts(t *testing.T) {
	b := newBench(t)
	first := b.upsert(nextjs()).Item.ID

	other := ItemInput{Identifiers: []string{"CVE-2026-1"}, Product: ptr("Next.js (site)"), Priority: ptr("P2"), Status: ptr("open")}
	b.refused(other, 409, "CVE-2026-1: id 1 (Next.js)")
	other.DistinctProduct = true
	second := b.upsert(other)
	if second.Result != Created || second.Item.ID == first {
		t.Fatalf("distinct product: %+v", second)
	}

	third := b.upsert(ItemInput{Identifiers: []string{"CVE-2026-2"}, Product: ptr("Next.js"), Priority: ptr("P3"), Status: ptr("open")}).Item.ID
	b.refused(ItemInput{Identifiers: []string{"CVE-2026-1", "CVE-2026-2"}, Product: ptr("Next.js")}, 409, "ids 1, 3")
	b.refused(ItemInput{ID: &third, Identifiers: []string{"CVE-2026-1"}}, 409, "already belongs to line 1")

	// Renaming onto a product that holds the same identifier is a clean conflict.
	before := b.dump()
	b.refused(ItemInput{ID: &second.Item.ID, Product: ptr("Next.js")}, 409, "already belongs to line 1")
	if b.dump() != before {
		t.Error("a refused write changed rows")
	}
	renamed := b.upsert(ItemInput{ID: &second.Item.ID, Product: ptr("Vercel runtime")})
	if !slices.Equal(renamed.Changed, []string{"product"}) || renamed.Item.Product != "Vercel runtime" {
		t.Fatalf("rename: %+v", renamed)
	}
	// Its identifiers moved with it.
	if got := b.upsert(ItemInput{Identifiers: []string{"CVE-2026-1"}, Product: ptr("vercel runtime")}); got.Item.ID != second.Item.ID || got.Result != Unchanged {
		t.Errorf("after the rename: %+v", got)
	}

	missing := int64(999)
	b.refused(ItemInput{ID: &missing}, 404, "999")
	b.refused(ItemInput{Product: ptr("x")}, 400, "identifiers")
	b.refused(ItemInput{Identifiers: []string{"CVE-9"}, Product: ptr("x")}, 400, "priority and status")
	b.refused(ItemInput{Identifiers: []string{"CVE-9"}, Product: ptr("x"), Priority: ptr("P1"), Status: ptr("open"),
		Machines: ptr([]MachineInput{{HostID: "nowhere"}})}, 400, `unknown machine "nowhere"`)
}

func TestDueDatesAndClosing(t *testing.T) {
	b := newBench(t)
	start := b.now
	in := nextjs()
	id := b.upsert(in).Item.ID
	due := func(v models.Vulnerability, want time.Time) {
		t.Helper()
		if v.DueAt == nil || !v.DueAt.Equal(want) {
			t.Errorf("due %v, want %v", v.DueAt, want)
		}
	}
	write := func(in ItemInput) models.Vulnerability {
		t.Helper()
		b.now = b.now.Add(time.Hour)
		in.ID = &id
		return b.upsert(in).Item
	}
	due(write(ItemInput{}), start.Add(7*24*time.Hour))

	v := write(ItemInput{Priority: ptr("P0")})
	raised := b.now
	due(v, raised.Add(24*time.Hour))
	// A lower priority keeps the start of the delay.
	due(write(ItemInput{Priority: ptr("P1")}), raised.Add(72*time.Hour))
	if v = write(ItemInput{Priority: ptr("P3")}); v.DueAt != nil {
		t.Errorf("P3 has a due date: %v", v.DueAt)
	}
	write(ItemInput{Priority: ptr("P1")})

	b.refused(ItemInput{ID: &id, Status: ptr("fixed")}, 400, "status_reason")
	v = write(ItemInput{Status: ptr("fixed"), StatusReason: ptr("16.5.2 read on 10/03")})
	closedAt := b.now
	if v.ClosedAt == nil || !v.ClosedAt.Equal(closedAt) || v.DueAt != nil {
		t.Errorf("closed: %+v", v)
	}
	// The reason of the previous status does not prove the next one.
	b.refused(ItemInput{ID: &id, Status: ptr("not_affected")}, 400, "status_reason")
	if v = write(ItemInput{Status: ptr("not_affected"), StatusReason: ptr("not installed")}); v.ClosedAt == nil || !v.ClosedAt.Equal(closedAt) {
		t.Errorf("still closed since the first closing: %+v", v.ClosedAt)
	}
	// Writing the same closed status again needs no proof.
	write(ItemInput{Status: ptr("not_affected")})

	v = write(ItemInput{Status: ptr("open")})
	if v.ClosedAt != nil || v.StatusReason != "" {
		t.Errorf("a reopened line keeps its closing or its proof: %+v", v)
	}
	due(v, b.now.Add(72*time.Hour))
}

func TestListOrderAndCounts(t *testing.T) {
	b := newBench(t)
	add := func(identifier, priority, status string) {
		t.Helper()
		b.upsert(ItemInput{Identifiers: []string{identifier}, Product: ptr(identifier), Priority: &priority, Status: &status, StatusReason: ptr("read")})
		b.now = b.now.Add(time.Minute)
	}
	add("A", "P3", "open")
	add("B", "P1", "to_check")
	add("C", "P1", "open")
	add("D", "P0", "fixed")
	names := func(active bool) string {
		t.Helper()
		items, err := b.svc.List(b.ctx, active)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, v := range items {
			out = append(out, v.Product)
		}
		return strings.Join(out, "")
	}
	// Priority, then the earliest due date; closed lines have none.
	if got := names(true); got != "BCA" {
		t.Errorf("active: %s", got)
	}
	if got := names(false); got != "DBCA" {
		t.Errorf("all: %s", got)
	}

	summary, err := b.svc.Summary(b.ctx)
	if err != nil || summary.LastRun != nil || summary.Counts != (models.VulnCounts{P1: 2, P3: 1}) {
		t.Fatalf("before any pass: %+v, %v", summary, err)
	}
	for _, in := range []RunInput{{RunDate: "2026-03-09", Verdict: "old", UndetailedP3: 9}, {RunDate: "2026-03-10", Verdict: "last", UndetailedP3: 4}} {
		if _, err := b.svc.RecordRun(b.ctx, mcp, in); err != nil {
			t.Fatal(err)
		}
	}
	add("E", "P0", "open")
	summary, err = b.svc.Summary(b.ctx)
	if err != nil || summary.LastRun.Verdict != "last" || summary.LastRun.Counts != (models.VulnCounts{P1: 2, P3: 5}) ||
		summary.Counts != (models.VulnCounts{P0: 1, P1: 2, P3: 5}) || summary.LastRun.NotVerified == nil {
		t.Errorf("summary: %+v %+v, %v", summary, summary.LastRun, err)
	}

	replaced, err := b.svc.RecordRun(b.ctx, mcp, RunInput{RunDate: "2026-03-10", Verdict: "again", NotVerified: []string{"x"}})
	if err != nil || replaced.Result != Updated || replaced.Run.Counts != (models.VulnCounts{P0: 1, P1: 2, P3: 1}) {
		t.Errorf("replaced: %+v, %v", replaced, err)
	}
	var runs int
	if err := b.db.QueryRow(b.ctx, `SELECT COUNT(*) FROM vulnwatch_runs`).Scan(&runs); err != nil || runs != 2 {
		t.Errorf("runs: %d, %v", runs, err)
	}
}

func TestRunRefused(t *testing.T) {
	b := newBench(t)
	ok := RunInput{RunDate: "2026-03-10", Verdict: "fine"}
	for name, change := range map[string]func(*RunInput){
		"not a date":          func(r *RunInput) { r.RunDate = "10/03/2026" },
		"in the future":       func(r *RunInput) { r.RunDate = "2026-03-12" },
		"too old":             func(r *RunInput) { r.RunDate = "2026-03-02" },
		"no verdict":          func(r *RunInput) { r.Verdict = " " },
		"long verdict":        func(r *RunInput) { r.Verdict = strings.Repeat("a", maxVerdict+1) },
		"negative P3":         func(r *RunInput) { r.UndetailedP3 = -1 },
		"empty not verified":  func(r *RunInput) { r.NotVerified = []string{""} },
		"too many unverified": func(r *RunInput) { r.NotVerified = make([]string, maxNotVerified+1) },
	} {
		in := ok
		change(&in)
		if _, err := b.svc.RecordRun(b.ctx, mcp, in); err == nil || apperr.From(err).HTTPStatus != 400 {
			t.Errorf("%s: %v", name, err)
		}
	}
	// Both ends of the window: a client east of the server, and a late recording.
	for _, date := range []string{"2026-03-11", "2026-03-03"} {
		in := ok
		in.RunDate = date
		if _, err := b.svc.RecordRun(b.ctx, mcp, in); err != nil {
			t.Errorf("%s: %v", date, err)
		}
	}
}

func TestConcurrentCreationGivesOneLine(t *testing.T) {
	b := newBench(t)
	var wg sync.WaitGroup
	results := make([]string, 8)
	for i := range results {
		wg.Add(1)
		go func() {
			defer wg.Done()
			out, err := b.svc.Upsert(context.Background(), mcp, nextjs())
			if err != nil {
				t.Error(err)
				return
			}
			results[i] = out.Result
		}()
	}
	wg.Wait()
	slices.Sort(results)
	var items int
	if err := b.db.QueryRow(b.ctx, `SELECT COUNT(*) FROM vulnwatch_items`).Scan(&items); err != nil {
		t.Fatal(err)
	}
	if items != 1 || results[0] != Created || results[1] != Unchanged || results[7] != Unchanged {
		t.Errorf("%d lines, %v", items, results)
	}
}

func TestContextVersion(t *testing.T) {
	b := newBench(t)
	web := Actor{Username: "remy"}
	empty, err := b.svc.Context(b.ctx)
	if err != nil || empty.Version != 0 || empty.Body != "" || empty.UpdatedAt != nil {
		t.Fatalf("empty: %+v, %v", empty, err)
	}
	saved, err := b.svc.SetContext(b.ctx, web, models.VulnContextUpdate{Body: "Exposed:\r\n\t<script>secret-host</script>"})
	if err != nil || saved.Version != 1 || saved.Body != "Exposed:\n\t<script>secret-host</script>" || saved.UpdatedBy != "remy" {
		t.Fatalf("saved: %+v, %v", saved, err)
	}
	_, err = b.svc.SetContext(b.ctx, web, models.VulnContextUpdate{Body: "overwrite", Version: 0})
	if e := apperr.From(err); err == nil || e.HTTPStatus != 409 || e.I18nKey != apperr.CodeVulnWatchContextConflict {
		t.Errorf("stale version: %v", err)
	}
	same, err := b.svc.SetContext(b.ctx, web, models.VulnContextUpdate{Body: saved.Body, Version: 1})
	if err != nil || same.Version != 1 {
		t.Errorf("identical: %+v, %v", same, err)
	}
	for _, body := range []string{strings.Repeat("é", maxContext+1), "a\u200Eb"} {
		_, err = b.svc.SetContext(b.ctx, web, models.VulnContextUpdate{Body: body, Version: 1})
		if e := apperr.From(err); err == nil || e.I18nKey != apperr.CodeVulnWatchContextInvalid {
			t.Errorf("invalid body: %v", err)
		}
	}
	got := b.audits()
	if len(got) != 1 || !strings.Contains(got[0], "version=1 length=0->") || strings.Contains(got[0], "secret-host") {
		t.Errorf("audit: %v", got)
	}
}

func TestAuditEntries(t *testing.T) {
	b := newBench(t)
	in := nextjs()
	in.Action = ptr("never-in-the-log")
	b.upsert(in)
	b.upsert(ItemInput{Identifiers: []string{"CVE-2026-1"}, Product: ptr("Next.js"), Priority: ptr("P1"),
		Action: ptr("still-not-in-the-log"), InstalledVersion: ptr(strings.Repeat("9", 150))})
	got := b.audits()
	if len(got) != 2 {
		t.Fatalf("entries: %v", got)
	}
	for i, want := range [][]string{
		{"vulnwatch_item_create remy", `product="Next.js"`, `priority="P2"`, `via="Claude" grant=g1`},
		{"vulnwatch_item_update remy", `priority="P2"->"P1"`, "action=changed", strings.Repeat("9", 80) + "…", `via="Claude" grant=g1`},
	} {
		for _, part := range want {
			if !strings.Contains(got[i], part) {
				t.Errorf("entry %d misses %q: %s", i, part, got[i])
			}
		}
		if strings.Contains(got[i], "in-the-log") || strings.Contains(got[i], strings.Repeat("9", 81)) {
			t.Errorf("entry %d holds a long text: %s", i, got[i])
		}
	}
}

// Without its audit entry, a change is not made.
func TestNoWriteWithoutAudit(t *testing.T) {
	b := newBench(t)
	id := b.upsert(nextjs()).Item.ID
	testutil.MustQuery(t, b.db, `ALTER TABLE audit_logs ADD CONSTRAINT refuse CHECK (action NOT LIKE 'vulnwatch\_%') NOT VALID`)
	before := b.dump()
	for name, write := range map[string]func() error{
		"create": func() error {
			_, err := b.svc.Upsert(b.ctx, mcp, ItemInput{Identifiers: []string{"X"}, Product: ptr("x"), Priority: ptr("P1"), Status: ptr("open")})
			return err
		},
		"update": func() error {
			_, err := b.svc.Upsert(b.ctx, mcp, ItemInput{ID: &id, Priority: ptr("P0"), Machines: ptr([]MachineInput{})})
			return err
		},
		"run": func() error {
			_, err := b.svc.RecordRun(b.ctx, mcp, RunInput{RunDate: "2026-03-10", Verdict: "v"})
			return err
		},
		"context": func() error {
			_, err := b.svc.SetContext(b.ctx, mcp, models.VulnContextUpdate{Body: "x"})
			return err
		},
		"decision": func() error {
			_, err := b.svc.Accept(b.ctx, owner, id, models.VulnDecisionUpdate{Reason: "r", Priority: "P2"})
			return err
		},
		"comment": func() error {
			_, err := b.svc.SetComment(b.ctx, owner, id, models.VulnCommentUpdate{Comment: "x"})
			return err
		},
		"delete": func() error { return b.svc.Delete(b.ctx, owner, id) },
	} {
		if err := write(); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if after := b.dump(); after != before {
		t.Errorf("written without audit:\n%s\n%s", before, after)
	}
}

func TestDeletedMachineKeepsItsName(t *testing.T) {
	b := newBench(t)
	b.upsert(nextjs())
	if err := b.db.DeleteHost(b.ctx, "web"); err != nil {
		t.Fatal(err)
	}
	items, err := b.svc.List(b.ctx, true)
	if err != nil {
		t.Fatal(err)
	}
	if m := items[0].Machines; len(m) != 2 || m[0].HostID != nil || m[0].Name != "web-01" || m[0].Kind != "" {
		t.Errorf("machines: %+v", m)
	}
	targets, err := b.svc.Targets(b.ctx)
	if err != nil || len(targets) != 1 || targets[0].ID != "db" {
		t.Errorf("a deleted machine is not counted: %+v, %v", targets, err)
	}
}

func TestTargetsCountTheActiveLinesOfEachMachine(t *testing.T) {
	b := newBench(t)
	targets := func() []models.VulnTarget {
		t.Helper()
		out, err := b.svc.Targets(b.ctx)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	if got := targets(); got == nil || len(got) != 0 {
		t.Fatalf("empty: %#v", got)
	}
	add := func(identifier, priority, status string, hosts ...string) int64 {
		t.Helper()
		machines := []MachineInput{}
		for _, h := range hosts {
			machines = append(machines, MachineInput{HostID: h})
		}
		return b.upsert(ItemInput{Identifiers: []string{identifier}, Product: ptr(identifier), Priority: &priority,
			Status: &status, StatusReason: ptr("read"), Machines: &machines}).Item.ID
	}
	add("A", "P1", "open", "web")
	add("B", "P3", "to_check", "web")
	add("C", "P0", "fixed", "web", "db")
	accepted := add("D", "P2", "open", "db")
	b.accept(accepted, "P2", nil)
	want := []models.VulnTarget{{ID: "web", Counts: models.VulnCounts{P1: 1, P3: 1}}}
	if got := targets(); !slices.Equal(got, want) {
		t.Errorf("fixed and accepted lines are left out: %+v", got)
	}
	// Its priority rose: the accepted line is back among the open ones.
	b.upsert(ItemInput{ID: &accepted, Priority: ptr("P1")})
	want = []models.VulnTarget{{ID: "db", Counts: models.VulnCounts{P1: 1}}, want[0]}
	if got := targets(); !slices.Equal(got, want) {
		t.Errorf("reappeared: %+v", got)
	}
}

func TestCap(t *testing.T) {
	b := newBench(t)
	id := b.upsert(nextjs()).Item.ID
	testutil.MustQuery(t, b.db, `INSERT INTO vulnwatch_items (product, product_key, priority, status, first_seen_at, updated_at, last_checked_at, due_from)
		SELECT 'p' || n, 'p' || n, 'P3', 'open', now(), now(), now(), now() FROM generate_series(1, 999) n`)
	b.refused(ItemInput{Identifiers: []string{"X"}, Product: ptr("x"), Priority: ptr("P1"), Status: ptr("open")}, 409, "1000")
	if got := b.upsert(ItemInput{ID: &id, Priority: ptr("P1")}); got.Result != Updated {
		t.Errorf("an existing line stays writable: %+v", got)
	}
}
