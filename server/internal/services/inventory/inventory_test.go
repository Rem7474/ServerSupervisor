package inventory

import (
	"strings"
	"testing"
	"time"

	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/models"
)

var now = time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)

func pkgSection(comps ...models.InventoryComponentReport) models.InventorySectionReport {
	return models.InventorySectionReport{Name: models.InventorySectionPackages, Status: models.InventoryOK, CollectedAt: now, Components: comps}
}

func pkg(name, version string) models.InventoryComponentReport {
	return models.InventoryComponentReport{Kind: models.InventoryKindPackage, Name: name, Arch: "amd64", Version: version}
}

func TestValidate_Refusals(t *testing.T) {
	report := func(s ...models.InventorySectionReport) *models.InventoryReport {
		return &models.InventoryReport{Schema: 1, AgentVersion: "1", Sections: s}
	}
	with := func(f func(*models.InventorySectionReport)) *models.InventoryReport {
		s := pkgSection(pkg("nginx", "1"))
		f(&s)
		return report(s)
	}
	many := make([]models.InventoryComponentReport, maxComponents+1)
	for i := range many {
		many[i] = pkg(strings.Repeat("a", i%200+1)+string(rune('b'+i/200%20))+strings.Repeat("c", i/4000), "1")
	}
	cases := map[string]*models.InventoryReport{
		"schema":            {Schema: 2, Sections: []models.InventorySectionReport{pkgSection()}},
		"no section":        report(),
		"section twice":     report(pkgSection(), pkgSection()),
		"component twice":   report(pkgSection(pkg("a", "1"), pkg("a", "2"))),
		"unknown section":   with(func(s *models.InventorySectionReport) { s.Name = "secrets" }),
		"bad status":        with(func(s *models.InventorySectionReport) { s.Status = "fine" }),
		"future date":       with(func(s *models.InventorySectionReport) { s.CollectedAt = now.Add(time.Hour) }),
		"no date":           with(func(s *models.InventorySectionReport) { s.CollectedAt = time.Time{} }),
		"unknown with data": with(func(s *models.InventorySectionReport) { s.Status = models.InventoryUnknown }),
		"foreign kind":      with(func(s *models.InventorySectionReport) { s.Components[0].Kind = models.InventoryKindContainer }),
		"no name":           with(func(s *models.InventorySectionReport) { s.Components[0].Name = "" }),
		"control character": with(func(s *models.InventorySectionReport) { s.Components[0].Version = "1\x1b[2J" }),
		"long value":        with(func(s *models.InventorySectionReport) { s.Components[0].Name = strings.Repeat("x", 257) }),
		"known and unknown": with(func(s *models.InventorySectionReport) { s.Components[0].UnknownReason = "why" }),
		"too many":          report(pkgSection(many...)),
	}
	for name, r := range cases {
		if Validate(r, now) == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if err := Validate(report(pkgSection(pkg("nginx", "1"))), now); err != nil {
		t.Errorf("valid report refused: %v", err)
	}
}

func stored(id int64, name string, version *string) database.InventoryRow {
	return database.InventoryRow{ID: id, Kind: models.InventoryKindPackage, Name: name, Arch: "amd64", Version: version}
}

func ptr[T any](v T) *T { return &v }

func changeNames(d database.InventoryDelta) string {
	var out []string
	for _, c := range d.Changes {
		out = append(out, c.Change+":"+c.Name)
	}
	return strings.Join(out, " ")
}

func TestDiff_FirstReadingIsABaseline(t *testing.T) {
	d := Diff(nil, nil, pkgSection(pkg("a", "1")))
	if len(d.Insert) != 1 || len(d.Changes) != 0 {
		t.Fatalf("got %+v", d)
	}
}

func TestDiff_RecordsWhatMoved(t *testing.T) {
	prev := &models.InventorySection{Status: models.InventoryOK, LastOKAt: ptr(now.Add(-6 * time.Hour))}
	d := Diff(prev, []database.InventoryRow{stored(1, "same", ptr("1")), stored(2, "up", ptr("1")), stored(3, "gone", ptr("1"))},
		pkgSection(pkg("same", "1"), pkg("up", "2"), pkg("new", "1")))
	if got := changeNames(d); got != "updated:up added:new removed:gone" {
		t.Errorf("changes = %q", got)
	}
	if len(d.Insert) != 1 || len(d.Update) != 1 || d.Update[0].ID != 2 || len(d.Delete) != 1 || d.Delete[0] != 3 {
		t.Errorf("unchanged rows must not be written: %+v", d)
	}
}

func TestDiff_FailedReadingRemovesNothing(t *testing.T) {
	prev := &models.InventorySection{Status: models.InventoryOK, LastOKAt: &now}
	failed := models.InventorySectionReport{Name: models.InventorySectionPackages, Status: models.InventoryUnknown, Reason: "timeout"}
	rows := []database.InventoryRow{stored(1, "a", ptr("1"))}
	d := Diff(prev, rows, failed)
	if len(d.Delete) != 0 || changeNames(d) != "unknown:packages" {
		t.Fatalf("got %+v", d)
	}
	prev.Status = models.InventoryUnknown
	if d = Diff(prev, rows, failed); len(d.Changes) != 0 {
		t.Errorf("still unknown is not a change: %+v", d.Changes)
	}
	if d = Diff(prev, rows, pkgSection(pkg("a", "2"))); changeNames(d) != "known:packages updated:a" {
		t.Errorf("changes made meanwhile must be recorded, got %q", changeNames(d))
	}
}

func TestDiff_UnknownComponentKeepsLastKnownVersion(t *testing.T) {
	read := now.Add(-6 * time.Hour)
	prev := &models.InventorySection{Status: models.InventoryOK, LastOKAt: &read}
	unknown := models.InventoryComponentReport{Kind: models.InventoryKindPackage, Name: "a", Arch: "amd64", UnknownReason: "unreadable"}
	d := Diff(prev, []database.InventoryRow{stored(1, "a", ptr("1"))}, pkgSection(unknown))
	if len(d.Update) != 1 || changeNames(d) != "unknown:a" {
		t.Fatalf("got %+v", d)
	}
	row := d.Update[0]
	if row.Version != nil || row.LastKnownVersion == nil || *row.LastKnownVersion != "1" || !row.LastKnownAt.Equal(read) {
		t.Errorf("version must be unknown, with the last known one dated: %+v", row)
	}

	// Another image: the version of the old one says nothing about it.
	moved := unknown
	moved.Digest = "sha256:new"
	if row = Diff(prev, []database.InventoryRow{stored(1, "a", ptr("1"))}, pkgSection(moved)).Update[0]; row.LastKnownVersion != nil {
		t.Errorf("last known version carried over to another image: %+v", row)
	}
}

func TestEvaluate_Status(t *testing.T) {
	full := func(age time.Duration) []models.InventorySection {
		var out []models.InventorySection
		for _, n := range expectedSections(models.InventoryTargetHost) {
			out = append(out, models.InventorySection{Name: n, Status: models.InventoryOK, CollectedAt: now.Add(-age), Components: 1})
		}
		return out
	}
	with := func(i int, f func(*models.InventorySection)) []models.InventorySection {
		s := full(time.Hour)
		f(&s[i])
		return s
	}
	const appsIdx, containersIdx = 7, 6
	cases := []struct {
		name     string
		sections []models.InventorySection
		contact  time.Duration
		want     string
	}{
		{"current", full(time.Hour), time.Minute, models.InventoryStatusCurrent},
		{"never", nil, time.Minute, models.InventoryStatusNever},
		{"stale while in contact", full(30 * time.Hour), time.Minute, models.InventoryStatusStale},
		{"silent", full(30 * time.Hour), 30 * time.Hour, models.InventoryStatusSilent},
		{"section missing", full(time.Hour)[1:], time.Minute, models.InventoryStatusIncomplete},
		{"section unreadable", with(0, func(s *models.InventorySection) { s.Status = models.InventoryUnknown }), time.Minute, models.InventoryStatusIncomplete},
		{"app unreadable", with(appsIdx, func(s *models.InventorySection) { s.Unknown = 1 }), time.Minute, models.InventoryStatusIncomplete},
		{"unlabelled container", with(containersIdx, func(s *models.InventorySection) { s.Unknown = 1 }), time.Minute, models.InventoryStatusCurrent},
		{"no docker", with(5, func(s *models.InventorySection) { s.Status = models.InventoryNotApplicable }), time.Minute, models.InventoryStatusCurrent},
	}
	for _, c := range cases {
		contact := now.Add(-c.contact)
		target := models.InventoryTarget{Kind: models.InventoryTargetHost, LastContactAt: &contact}
		evaluate(&target, c.sections, now)
		if target.Status != c.want {
			t.Errorf("%s: %s, want %s (%+v)", c.name, target.Status, c.want, target.Issues)
		}
	}
}
