package vulnwatch

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/serversupervisor/server/internal/apperr"
	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/models"
)

var owner = Actor{Username: "remy", IP: "192.0.2.1"}

func (b *bench) accept(id int64, priority string, reviewOn *string) *models.Vulnerability {
	b.t.Helper()
	v, err := b.svc.Accept(b.ctx, owner, id, models.VulnDecisionUpdate{Reason: "Internal network only.", Priority: priority, ReviewOn: reviewOn})
	if err != nil {
		b.t.Fatal(err)
	}
	return v
}

func (b *bench) line(id int64) models.Vulnerability {
	b.t.Helper()
	items, err := b.svc.List(b.ctx, false)
	if err != nil {
		b.t.Fatal(err)
	}
	i := slices.IndexFunc(items, func(v models.Vulnerability) bool { return v.ID == id })
	if i < 0 {
		b.t.Fatalf("no line %d", id)
	}
	return items[i]
}

func (b *bench) summary() *models.VulnSummary {
	b.t.Helper()
	s, err := b.svc.Summary(b.ctx)
	if err != nil {
		b.t.Fatal(err)
	}
	return s
}

func (b *bench) run(date, verdict string) models.VulnRun {
	b.t.Helper()
	out, err := b.svc.RecordRun(b.ctx, mcp, RunInput{RunDate: date, Verdict: verdict})
	if err != nil {
		b.t.Fatal(err)
	}
	return out.Run
}

func TestAPassNeverTouchesTheOwnersColumns(t *testing.T) {
	b := newBench(t)
	id := b.upsert(nextjs()).Item.ID
	b.accept(id, "P2", ptr("2026-06-01"))
	if _, err := b.svc.SetComment(b.ctx, owner, id, models.VulnCommentUpdate{Comment: "Patch in April."}); err != nil {
		t.Fatal(err)
	}
	columns := func() string {
		t.Helper()
		var out string
		if err := b.db.QueryRow(b.ctx, `SELECT jsonb_build_array(risk_accepted_at, risk_accepted_by, risk_reason, risk_priority,
			risk_review_on, owner_comment, owner_updated_at)::text FROM vulnwatch_items WHERE id = $1`, id).Scan(&out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	before := columns()
	b.now = b.now.Add(time.Hour)
	changed := nextjs()
	changed.Priority, changed.Status, changed.StatusReason = ptr("P0"), ptr("fixed"), ptr("16.5.2 read")
	changed.FixedVersion, changed.Action, changed.Machines = ptr("16.6.0"), ptr("Nothing left."), ptr([]MachineInput{})
	// The same pass, a changed one, a reopening, and an unchanged write.
	for _, in := range []ItemInput{nextjs(), changed, nextjs(), nextjs()} {
		b.upsert(in)
		b.run("2026-03-10", "pass")
		if after := columns(); after != before {
			t.Fatalf("owner columns changed:\n%s\n%s", before, after)
		}
	}
}

func TestAcceptedRisk(t *testing.T) {
	b := newBench(t)
	id := b.upsert(nextjs()).Item.ID
	v := b.accept(id, "P2", ptr("2026-03-20"))
	d := v.Decision
	if !v.Accepted || v.DueAt != nil || d == nil || d.AcceptedBy != "remy" || !d.AcceptedAt.Equal(b.now) ||
		d.Reason != "Internal network only." || d.Priority != "P2" || *d.ReviewOn != "2026-03-20" || d.PriorityRaised || d.ReviewDue {
		t.Fatalf("accepted: %+v %+v", v, d)
	}
	// Out of the active lines and of every count, still in the full list.
	applies := func(want bool) {
		t.Helper()
		v := b.line(id)
		active, err := b.svc.List(b.ctx, true)
		if err != nil {
			t.Fatal(err)
		}
		counted, accepted := 1, 0
		if want {
			counted, accepted = 0, 1
		}
		s := b.summary()
		run := b.run(b.now.Format(time.DateOnly), "pass")
		total := func(c models.VulnCounts) int { return c.P0 + c.P1 + c.P2 + c.P3 }
		if v.Accepted != want || (v.DueAt == nil) != (want || v.Priority == "P3") || v.Decision == nil || len(active) != counted ||
			total(s.Counts) != counted || s.Accepted != accepted || total(run.Counts) != counted {
			t.Errorf("applies=%t: %+v %+v, active %d, %+v, run %+v", want, v, v.Decision, len(active), s, run.Counts)
		}
	}
	applies(true)

	b.upsert(ItemInput{ID: &id, Priority: ptr("P1")})
	applies(false)
	if d := b.line(id).Decision; !d.PriorityRaised || d.ReviewDue || d.Priority != "P2" {
		t.Errorf("raised: %+v", d)
	}
	// Back to the priority of the decision, or below it, it applies again.
	b.upsert(ItemInput{ID: &id, Priority: ptr("P2")})
	applies(true)
	b.upsert(ItemInput{ID: &id, Priority: ptr("P3")})
	applies(true)

	b.now = time.Date(2026, 3, 20, 23, 0, 0, 0, time.UTC)
	applies(true)
	b.now = b.now.Add(2 * time.Hour)
	applies(false)
	if d := b.line(id).Decision; !d.ReviewDue || d.PriorityRaised {
		t.Errorf("review due: %+v", d)
	}

	// Accepting again replaces the decision.
	if v := b.accept(id, "P3", nil); !v.Accepted || v.Decision.ReviewOn != nil || !v.Decision.AcceptedAt.Equal(b.now) {
		t.Errorf("accepted again: %+v", v.Decision)
	}
	b.upsert(ItemInput{ID: &id, Status: ptr("fixed"), StatusReason: ptr("read")})
	if v := b.line(id); v.Accepted || v.Decision == nil || b.summary().Accepted != 0 {
		t.Errorf("a closed line keeps its decision without being accepted: %+v", v)
	}
	b.upsert(ItemInput{ID: &id, Status: ptr("to_check")})
	applies(true)
}

func TestDecisionRules(t *testing.T) {
	b := newBench(t)
	id := b.upsert(nextjs()).Item.ID
	ok := models.VulnDecisionUpdate{Reason: "r", Priority: "P2"}
	refused := func(id int64, in models.VulnDecisionUpdate, status int, code string) {
		t.Helper()
		_, err := b.svc.Accept(b.ctx, owner, id, in)
		if e := apperr.From(err); err == nil || e.HTTPStatus != status || e.I18nKey != code {
			t.Errorf("%+v: want %d %s, got %v", in, status, code, err)
		}
	}
	for _, change := range []func(*models.VulnDecisionUpdate){
		func(d *models.VulnDecisionUpdate) { d.Reason = "  " },
		func(d *models.VulnDecisionUpdate) { d.Reason = "a\nb" },
		func(d *models.VulnDecisionUpdate) { d.Reason = "a\u202Eb" },
		func(d *models.VulnDecisionUpdate) { d.Reason = strings.Repeat("é", maxRiskReason+1) },
		func(d *models.VulnDecisionUpdate) { d.Priority = "" },
		func(d *models.VulnDecisionUpdate) { d.ReviewOn = ptr("20/03/2026") },
		func(d *models.VulnDecisionUpdate) { d.ReviewOn = ptr("2026-02-30") },
		func(d *models.VulnDecisionUpdate) { d.ReviewOn = ptr("2026-03-09") },
		func(d *models.VulnDecisionUpdate) { d.ReviewOn = ptr("2031-03-11") },
	} {
		in := ok
		change(&in)
		refused(id, in, 400, apperr.CodeVulnWatchDecisionInvalid)
	}
	refused(999, ok, 404, apperr.CodeVulnWatchItemNotFound)
	refused(id, models.VulnDecisionUpdate{Reason: "r", Priority: "P1"}, 409, apperr.CodeVulnWatchPriorityChanged)
	if got := b.audits(); len(got) != 1 || b.line(id).Decision != nil {
		t.Fatalf("a refused decision wrote something: %v", got)
	}

	// Both ends of the review window.
	for _, date := range []string{"2026-03-10", "2031-03-10"} {
		b.accept(id, "P2", &date)
	}
	first := b.line(id).Decision.AcceptedAt
	b.now = b.now.Add(time.Hour)
	if v := b.accept(id, "P2", ptr("2031-03-10")); !v.Decision.AcceptedAt.Equal(first) {
		t.Errorf("the same decision was rewritten: %+v", v.Decision)
	}
	for range 2 {
		v, err := b.svc.Unaccept(b.ctx, owner, id)
		if err != nil || v.Decision != nil || v.Accepted || v.DueAt == nil {
			t.Fatalf("removed: %+v, %v", v, err)
		}
	}
	got := b.audits()
	if len(got) != 4 || !strings.HasPrefix(got[1], "vulnwatch_decision_set remy") || !strings.HasPrefix(got[3], "vulnwatch_decision_remove remy") {
		t.Fatalf("audit: %v", got)
	}
	for _, part := range []string{`product="Next.js"`, `priority="P2"`, `reason="Internal network only."`, `review_on="2026-03-10"`} {
		if !strings.Contains(got[1], part) {
			t.Errorf("audit misses %q: %s", part, got[1])
		}
	}

	b.upsert(ItemInput{ID: &id, Status: ptr("not_affected"), StatusReason: ptr("read")})
	refused(id, ok, 409, apperr.CodeVulnWatchItemClosed)
}

func TestCommentAndDelete(t *testing.T) {
	b := newBench(t)
	id := b.upsert(nextjs()).Item.ID
	comment := func(id int64, text string) (*models.Vulnerability, error) {
		return b.svc.SetComment(b.ctx, owner, id, models.VulnCommentUpdate{Comment: text})
	}
	for _, text := range []string{strings.Repeat("é", maxComment+1), "a\tb", "a\u200Bb"} {
		if _, err := comment(id, text); err == nil || apperr.From(err).I18nKey != apperr.CodeVulnWatchCommentInvalid {
			t.Errorf("%q: %v", text, err)
		}
	}
	for range 2 {
		v, err := comment(id, " never-logged\r\nsecond line ")
		if err != nil || v.OwnerComment != "never-logged\nsecond line" || v.OwnerUpdatedAt == nil || !v.UpdatedAt.Equal(b.now) {
			t.Fatalf("comment: %+v, %v", v, err)
		}
	}
	if v, err := comment(id, ""); err != nil || v.OwnerComment != "" {
		t.Fatalf("removed: %+v, %v", v, err)
	}
	got := b.audits()
	if len(got) != 3 || !strings.Contains(got[1], "vulnwatch_comment_update remy") || !strings.Contains(got[1], "length=0->24") ||
		strings.Contains(strings.Join(got, " "), "never-logged") {
		t.Fatalf("audit: %v", got)
	}

	if err := b.svc.Delete(b.ctx, owner, id); err != nil {
		t.Fatal(err)
	}
	var rows int
	if err := b.db.QueryRow(b.ctx, `SELECT (SELECT COUNT(*) FROM vulnwatch_items) + (SELECT COUNT(*) FROM vulnwatch_identifiers)
		+ (SELECT COUNT(*) FROM vulnwatch_item_targets)`).Scan(&rows); err != nil || rows != 0 {
		t.Errorf("%d rows left, %v", rows, err)
	}
	if last := b.audits()[3]; !strings.Contains(last, `vulnwatch_item_delete remy item=1 product="Next.js" identifiers="CVE-2026-1 GHSA-AAAA"`) {
		t.Errorf("audit: %s", last)
	}
	for name, err := range map[string]error{"delete": b.svc.Delete(b.ctx, owner, id), "comment": func() error { _, err := comment(id, "x"); return err }()} {
		if err == nil || apperr.From(err).I18nKey != apperr.CodeVulnWatchItemNotFound {
			t.Errorf("%s of an unknown line: %v", name, err)
		}
	}
}

func TestRecentlyClosedAndHistory(t *testing.T) {
	b := newBench(t)
	closing := func(identifier string) {
		t.Helper()
		b.now = b.now.Add(time.Hour)
		b.upsert(ItemInput{Identifiers: []string{identifier}, Product: &identifier, Priority: ptr("P1"), Status: ptr("fixed"), StatusReason: ptr("read")})
	}
	names := func() []string {
		t.Helper()
		list := b.summary().RecentlyClosed
		if list == nil {
			t.Fatal("recently_closed is null")
		}
		out := make([]string, len(list))
		for i, v := range list {
			out[i] = v.Product
		}
		return out
	}
	want := func(products ...string) {
		t.Helper()
		if got := names(); !slices.Equal(got, products) {
			t.Errorf("recently closed: %v, want %v", got, products)
		}
	}
	closing("A")
	want()
	b.run("2026-03-08", "first")
	want("A")
	closing("B")
	want("B", "A")
	b.run("2026-03-09", "second")
	// Since the pass before the last one: the first.
	want("B")
	closing("C")
	b.run("2026-03-10", "third")
	want("C")

	runs, err := b.svc.Runs(b.ctx)
	if err != nil || len(runs) != 3 || runs[0].Verdict != "third" || runs[2].Verdict != "first" {
		t.Errorf("runs: %+v, %v", runs, err)
	}
}

func TestHistoryIsBounded(t *testing.T) {
	b := newBench(t)
	if runs, err := b.svc.Runs(b.ctx); err != nil || runs == nil || len(runs) != 0 {
		t.Errorf("empty: %v, %v", runs, err)
	}
	if err := b.db.InVulnTx(b.ctx, func(tx *database.VulnTx) error {
		for i := range maxRuns + 1 {
			date := time.Date(2020, 1, 1+i, 0, 0, 0, 0, time.UTC).Format(time.DateOnly)
			if err := tx.SaveRun(b.ctx, &database.VulnRunRow{VulnRun: models.VulnRun{RunDate: date, Verdict: "v", NotVerified: []string{}, RecordedAt: b.now}}); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if runs, err := b.svc.Runs(b.ctx); err != nil || len(runs) != maxRuns || runs[maxRuns-1].RunDate != "2020-01-02" {
		t.Errorf("%d runs, %v", len(runs), err)
	}
}
