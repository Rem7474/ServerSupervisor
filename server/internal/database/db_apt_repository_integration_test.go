package database_test

import (
	"context"
	"testing"

	"github.com/serversupervisor/server/internal/models"
	"github.com/serversupervisor/server/internal/testutil"
)

func TestAptRepositoryHealth(t *testing.T) {
	db := testutil.NewPostgresDB(t)
	ctx := context.Background()
	if err := db.RegisterHost(ctx, &models.Host{ID: "apt-h1", Name: "h1", APIKey: "k", Status: "online"}); err != nil {
		t.Fatal(err)
	}

	if got, err := db.GetAptRepositoryHealth(ctx, "apt-h1"); err != nil || got != nil {
		t.Fatalf("a host that never reported is unknown, got %+v, %v", got, err)
	}
	problems := []models.AptRepositoryProblem{{ID: "0123456789abcdef", Kind: models.AptKindNotFound, Repository: "https://a.invalid", Suite: "jammy"}}
	for i, want := range []bool{true, false} {
		changed, err := db.UpsertAptRepositoryHealth(ctx, "apt-h1", problems)
		if err != nil || changed != want {
			t.Fatalf("write %d: changed = %v, %v", i, changed, err)
		}
	}
	if err := db.UpsertAptStatus(ctx, &models.AptStatus{HostID: "apt-h1", PackageList: "[]", CVEList: "[]"}); err != nil {
		t.Fatal(err)
	}
	status, err := db.GetAptStatus(ctx, "apt-h1")
	if err != nil || status.Repositories == nil || len(status.Repositories.Problems) != 1 {
		t.Fatalf("status = %+v, %v", status, err)
	}
	all, err := db.GetAptStatusAll(ctx)
	if err != nil || all["apt-h1"].Repositories.Problems[0].Suite != "jammy" {
		t.Fatalf("all = %+v, %v", all, err)
	}

	if _, err := db.UpsertAptRepositoryHealth(ctx, "apt-h1", nil); err != nil {
		t.Fatal(err)
	}
	if got, err := db.GetAptRepositoryHealth(ctx, "apt-h1"); err != nil || got == nil || len(got.Problems) != 0 {
		t.Fatalf("solved problems leave an empty list, got %+v, %v", got, err)
	}
	if err := db.DeleteHost(ctx, "apt-h1"); err != nil {
		t.Fatal(err)
	}
	if got, err := db.GetAptRepositoryHealth(ctx, "apt-h1"); err != nil || got != nil {
		t.Fatalf("deleted with its host, got %+v, %v", got, err)
	}
}
