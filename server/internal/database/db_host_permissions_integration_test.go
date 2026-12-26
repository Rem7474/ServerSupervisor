package database_test

import (
	"context"
	"testing"

	"github.com/serversupervisor/server/internal/models"
	"github.com/serversupervisor/server/internal/testutil"
)

// An account is limited by having entries: the end of its hosts must not read
// as the end of its limit.
func TestHostPermissions_DeletedHost(t *testing.T) {
	db := testutil.NewPostgresDB(t)
	ctx := context.Background()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []string{"a", "b", "c"} {
		must(db.RegisterHost(ctx, &models.Host{ID: id, Name: id, Hostname: id, Status: "online"}))
	}
	expect := func(when, host string, restricted bool, level string) {
		t.Helper()
		gotRestricted, gotLevel, err := db.GetHostAccess(ctx, "alice", host)
		must(err)
		perms, err := db.ListUserHostPermissions(ctx, "alice")
		must(err)
		if gotRestricted != restricted || gotLevel != level || (len(perms) > 0) != restricted {
			t.Errorf("%s, host %s: restricted=%v level=%q with %d entries, want %v %q", when, host, gotRestricted, gotLevel, len(perms), restricted, level)
		}
	}

	must(db.SetHostPermission(ctx, "alice", "a", "operator"))
	must(db.DeleteHost(ctx, "a"))
	expect("only host deleted", "b", true, "")

	must(db.SetHostPermission(ctx, "alice", "b", "viewer"))
	expect("another host granted", "b", true, "viewer")
	expect("another host granted", "c", true, "")

	// An administrator who removes the last entry in sight lifts the limit.
	must(db.DeleteHostPermission(ctx, "alice", "b"))
	expect("last entry removed", "c", false, "")

	if err := db.SetHostPermission(ctx, "alice", "a", "viewer"); err == nil {
		t.Error("access granted to a host that does not exist")
	}
	expect("grant refused", "c", false, "")
}
