package inventory

import (
	"time"

	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/models"
)

type componentKey struct{ kind, scope, name, arch string }

func keyOf(kind, scope, name, arch string) componentKey { return componentKey{kind, scope, name, arch} }

const kindSection = "section"

// Diff compares a section as stored with the same section as just read, and
// says what to write. It never turns a failed reading into removed components:
// only a successful one can say that something is gone.
func Diff(prev *models.InventorySection, stored []database.InventoryRow, next models.InventorySectionReport) database.InventoryDelta {
	var d database.InventoryDelta
	wasUnknown := prev != nil && prev.Status == models.InventoryUnknown

	if next.Status == models.InventoryUnknown {
		if prev != nil && !wasUnknown {
			d.Changes = append(d.Changes, models.InventoryChange{Change: "unknown", Kind: kindSection, Name: next.Name, Reason: next.Reason})
		}
		return d
	}
	if wasUnknown {
		d.Changes = append(d.Changes, models.InventoryChange{Change: "known", Kind: kindSection, Name: next.Name})
	}

	// The first successful reading is the starting point, not a list of changes.
	baseline := prev != nil && (prev.LastOKAt != nil || prev.Status == models.InventoryNotApplicable)
	var lastOK *time.Time
	if prev != nil {
		lastOK = prev.LastOKAt
	}

	old := make(map[componentKey]database.InventoryRow, len(stored))
	for _, r := range stored {
		old[keyOf(r.Kind, r.Scope, r.Name, r.Arch)] = r
	}
	for _, c := range next.Components {
		k := keyOf(c.Kind, c.Scope, c.Name, c.Arch)
		row := rowOf(c)
		before, exists := old[k]
		if !exists {
			d.Insert = append(d.Insert, row)
			if baseline {
				d.Record(models.InventoryChange{
					Change: "added", Kind: c.Kind, Scope: c.Scope, Name: c.Name,
					NewVersion: row.Version, NewTag: c.Tag, NewDigest: c.Digest, Reason: c.UnknownReason,
				})
			}
			continue
		}
		delete(old, k)
		change, dirty := compare(before, &row, lastOK)
		if dirty {
			row.ID = before.ID
			d.Update = append(d.Update, row)
		}
		if change != "" {
			d.Record(models.InventoryChange{
				Change: change, Kind: c.Kind, Scope: c.Scope, Name: c.Name,
				OldVersion: firstKnown(before.Version, before.LastKnownVersion), NewVersion: row.Version,
				OldTag: before.Tag, NewTag: c.Tag, OldDigest: before.Digest, NewDigest: c.Digest, Reason: c.UnknownReason,
			})
		}
	}
	for _, r := range stored { // stored order, so the history is deterministic
		if _, gone := old[keyOf(r.Kind, r.Scope, r.Name, r.Arch)]; !gone {
			continue
		}
		d.Delete = append(d.Delete, r.ID)
		d.Record(models.InventoryChange{
			Change: "removed", Kind: r.Kind, Scope: r.Scope, Name: r.Name,
			OldVersion: firstKnown(r.Version, r.LastKnownVersion), OldTag: r.Tag, OldDigest: r.Digest,
		})
	}
	return d
}

func rowOf(c models.InventoryComponentReport) database.InventoryRow {
	r := database.InventoryRow{
		Kind: c.Kind, Scope: c.Scope, Name: c.Name, Arch: c.Arch,
		UnknownReason: c.UnknownReason, InstalledVersion: c.InstalledVersion,
		Image: c.Image, Tag: c.Tag, Digest: c.Digest,
	}
	if c.Version != "" {
		v := c.Version
		r.Version = &v
	}
	return r
}

func firstKnown(a, b *string) *string {
	if a != nil {
		return a
	}
	return b
}

// compare completes the new row from the stored one and names the change.
// dirty tells whether the row must be rewritten.
func compare(before database.InventoryRow, row *database.InventoryRow, lastOK *time.Time) (change string, dirty bool) {
	sameArtifact := before.Image == row.Image && before.Tag == row.Tag && before.Digest == row.Digest
	switch {
	case before.Version != nil && row.Version != nil:
		if *before.Version != *row.Version || !sameArtifact {
			change = "updated"
		}
	case before.Version != nil:
		if sameArtifact {
			change = "unknown"
			row.LastKnownVersion, row.LastKnownAt = before.Version, lastOK
		} else { // another image: the old version says nothing about this one
			change = "updated"
		}
	case row.Version != nil:
		change = "known"
		if before.LastKnownVersion != nil && *before.LastKnownVersion != *row.Version {
			change = "updated"
		}
	default:
		if sameArtifact {
			row.LastKnownVersion, row.LastKnownAt = before.LastKnownVersion, before.LastKnownAt
		} else {
			change = "updated"
		}
	}
	return change, change != "" || before.UnknownReason != row.UnknownReason || before.InstalledVersion != row.InstalledVersion
}
