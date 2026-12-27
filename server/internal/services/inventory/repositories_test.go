package inventory

import (
	"testing"

	"github.com/serversupervisor/server/internal/models"
)

func TestMarkUnreliableUpdates(t *testing.T) {
	broken := &models.AptRepositoryReport{Problems: []models.AptRepositoryProblem{{Kind: models.AptKindNotFound}}}
	cases := map[string]struct {
		kind, status string
		repositories *models.AptRepositoryReport
		incomplete   bool
		wantStatus   string
	}{
		"broken repository":       {models.InventoryTargetHost, models.InventoryStatusCurrent, broken, true, models.InventoryStatusIncomplete},
		"a worse status is kept":  {models.InventoryTargetHost, models.InventoryStatusSilent, broken, true, models.InventoryStatusSilent},
		"every repository fine":   {models.InventoryTargetHost, models.InventoryStatusCurrent, &models.AptRepositoryReport{}, false, models.InventoryStatusCurrent},
		"agent that does not say": {models.InventoryTargetHost, models.InventoryStatusCurrent, nil, false, models.InventoryStatusCurrent},
		"not a supervised host":   {models.InventoryTargetStandalone, models.InventoryStatusCurrent, broken, false, models.InventoryStatusCurrent},
	}
	for name, tc := range cases {
		target := models.InventoryTarget{Kind: tc.kind, Status: tc.status}
		markUnreliableUpdates(&target, tc.repositories)
		if target.SecurityUpdatesIncomplete != tc.incomplete || target.Status != tc.wantStatus || (len(target.Issues) == 1) != tc.incomplete {
			t.Errorf("%s: %+v", name, target)
		}
	}
}
