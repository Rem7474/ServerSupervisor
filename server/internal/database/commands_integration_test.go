package database_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/models"
	"github.com/serversupervisor/server/internal/testutil"
)

const testHostID = "host-cmd-test"

func seedTestHost(t *testing.T, db *database.DB) {
	t.Helper()
	if err := db.RegisterHost(context.Background(), &models.Host{
		ID: testHostID, Name: "cmd-test", Hostname: "cmd.local", Status: "online",
	}); err != nil {
		t.Fatalf("register host: %v", err)
	}
}

func TestRemoteCommand_CreateAndClaimAtomically(t *testing.T) {
	db := testutil.NewPostgresDB(t)
	seedTestHost(t, db)
	ctx := context.Background()

	cmd, err := db.CreateRemoteCommand(ctx, testHostID, "docker", "restart", "nginx", "{}", "alice", nil)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if cmd.ID == "" {
		t.Fatal("created command must have a UUID")
	}
	if cmd.Status != "pending" {
		t.Errorf("expected status=pending, got %q", cmd.Status)
	}

	claimed, err := db.ClaimPendingRemoteCommands(ctx, testHostID)
	if err != nil {
		t.Fatalf("claim: %v", err)
	}
	if len(claimed) != 1 || claimed[0].ID != cmd.ID {
		t.Fatalf("claim mismatch: %+v", claimed)
	}

	// Re-claiming must yield zero — the row is now in 'running' state.
	again, err := db.ClaimPendingRemoteCommands(ctx, testHostID)
	if err != nil {
		t.Fatalf("re-claim: %v", err)
	}
	if len(again) != 0 {
		t.Fatalf("a claimed command must not be re-claimable, got %+v", again)
	}
}

// TestRemoteCommand_ConcurrentClaimNeverDuplicates exercises the SKIP LOCKED
// path: with N agents calling Claim concurrently, a given command must end up
// in exactly one of the result sets — never zero, never two.
func TestRemoteCommand_ConcurrentClaimNeverDuplicates(t *testing.T) {
	db := testutil.NewPostgresDB(t)
	seedTestHost(t, db)
	ctx := context.Background()

	const n = 10
	for i := 0; i < n; i++ {
		if _, err := db.CreateRemoteCommand(ctx, testHostID, "docker", "restart", "svc", "{}", "tester", nil); err != nil {
			t.Fatalf("create %d: %v", i, err)
		}
	}

	const workers = 5
	results := make([][]string, workers)
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			cmds, err := db.ClaimPendingRemoteCommands(ctx, testHostID)
			if err != nil {
				t.Errorf("worker %d claim: %v", idx, err)
				return
			}
			ids := make([]string, 0, len(cmds))
			for _, c := range cmds {
				ids = append(ids, c.ID)
			}
			results[idx] = ids
		}(w)
	}
	wg.Wait()

	seen := map[string]int{}
	for _, ids := range results {
		for _, id := range ids {
			seen[id]++
		}
	}
	if len(seen) != n {
		t.Errorf("expected %d distinct commands across workers, got %d", n, len(seen))
	}
	for id, count := range seen {
		if count != 1 {
			t.Errorf("command %s claimed %d times — SKIP LOCKED broken", id, count)
		}
	}
}

func TestRemoteCommand_StatusTransition(t *testing.T) {
	db := testutil.NewPostgresDB(t)
	seedTestHost(t, db)
	ctx := context.Background()

	cmd, err := db.CreateRemoteCommand(ctx, testHostID, "apt", "update", "", "{}", "tester", nil)
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	if err := db.UpdateRemoteCommandStatus(ctx, cmd.ID, "completed", "ok"); err != nil {
		t.Fatalf("update status: %v", err)
	}

	got, err := db.GetRemoteCommandByID(ctx, cmd.ID)
	if err != nil {
		t.Fatalf("fetch: %v", err)
	}
	if got.Status != "completed" {
		t.Errorf("status=%q, want completed", got.Status)
	}
	if got.Output != "ok" {
		t.Errorf("output=%q, want ok", got.Output)
	}
	if got.EndedAt == nil {
		t.Error("ended_at must be set on terminal status")
	}
}

func TestCleanupStalledCommands_FailsOldPendingAndCascadesToAudit(t *testing.T) {
	db := testutil.NewPostgresDB(t)
	seedTestHost(t, db)
	ctx := context.Background()

	// Insert audit log row first since remote_commands.audit_log_id FK SET NULL.
	auditID, err := db.CreateAuditLog(ctx, "tester", "test", testHostID, "127.0.0.1", "test", "pending")
	if err != nil {
		t.Fatalf("create audit: %v", err)
	}

	cmd, err := db.CreateRemoteCommand(ctx, testHostID, "docker", "stop", "svc", "{}", "tester", &auditID)
	if err != nil {
		t.Fatalf("create cmd: %v", err)
	}

	// Force the row to look old enough for cleanup to consider it stalled.
	testutil.MustQuery(t, db,
		`UPDATE remote_commands SET created_at = NOW() - INTERVAL '20 minutes' WHERE id = $1`, cmd.ID)

	// Trigger cleanup with a 10-minute threshold — our row is 20 minutes old.
	if err := db.CleanupStalledCommands(ctx, 10); err != nil {
		t.Fatalf("cleanup: %v", err)
	}

	got, err := db.GetRemoteCommandByID(ctx, cmd.ID)
	if err != nil {
		t.Fatalf("fetch cmd: %v", err)
	}
	if got.Status != "failed" {
		t.Errorf("cleanup must mark stalled cmd as failed, got %q", got.Status)
	}

	// Audit log must be reconciled as failed too.
	row := db.QueryRow(ctx, `SELECT status FROM audit_logs WHERE id = $1`, auditID)
	var status string
	if err := row.Scan(&status); err != nil {
		t.Fatalf("scan audit status: %v", err)
	}
	if status != "failed" {
		t.Errorf("cleanup did not cascade to audit_log: status=%q", status)
	}

	_ = time.Now() // keeps the time import used (we may add timed assertions later).
}

// TestCleanupStalledCommands_ActivityHeartbeatPreventsReap guards the activity-based
// reaping: a running command whose row is older than the threshold must NOT be failed
// as long as its activity was refreshed recently (the per-report heartbeat). Without a
// recent heartbeat the same row is reaped — proving the COALESCE keys off activity.
func TestCleanupStalledCommands_ActivityHeartbeatPreventsReap(t *testing.T) {
	db := testutil.NewPostgresDB(t)
	seedTestHost(t, db)
	ctx := context.Background()

	cmd, err := db.CreateRemoteCommand(ctx, testHostID, "apt", "update", "", "{}", "tester", nil)
	if err != nil {
		t.Fatalf("create cmd: %v", err)
	}
	if _, err := db.ClaimPendingRemoteCommands(ctx, testHostID); err != nil {
		t.Fatalf("claim: %v", err)
	}

	// Simulate a command that started 20 minutes ago and has been streaming output:
	// created/started are old, but the heartbeat bumped activity to NOW().
	testutil.MustQuery(t, db,
		`UPDATE remote_commands
		 SET created_at = NOW() - INTERVAL '20 minutes',
		     started_at = NOW() - INTERVAL '20 minutes'
		 WHERE id = $1`, cmd.ID)
	if err := db.TouchRunningCommandsActivity(ctx, testHostID); err != nil {
		t.Fatalf("touch activity: %v", err)
	}

	if err := db.CleanupHostStalledCommands(ctx, testHostID, 10); err != nil {
		t.Fatalf("cleanup (active): %v", err)
	}
	got, err := db.GetRemoteCommandByID(ctx, cmd.ID)
	if err != nil {
		t.Fatalf("fetch cmd: %v", err)
	}
	if got.Status != "running" {
		t.Fatalf("recently-active command must survive cleanup, got %q", got.Status)
	}

	// Now let the heartbeat go stale (last activity 20 minutes ago) → must be reaped.
	testutil.MustQuery(t, db,
		`UPDATE remote_commands SET last_activity_at = NOW() - INTERVAL '20 minutes' WHERE id = $1`, cmd.ID)
	if err := db.CleanupHostStalledCommands(ctx, testHostID, 10); err != nil {
		t.Fatalf("cleanup (stale): %v", err)
	}
	got, err = db.GetRemoteCommandByID(ctx, cmd.ID)
	if err != nil {
		t.Fatalf("fetch cmd: %v", err)
	}
	if got.Status != "failed" {
		t.Errorf("inactive command must be reaped, got %q", got.Status)
	}
}

func TestFailRunningCommandsOnAgentReconnect_OnlyTouchesGivenHost(t *testing.T) {
	db := testutil.NewPostgresDB(t)
	seedTestHost(t, db) // host-cmd-test
	ctx := context.Background()
	otherID := "host-other"
	if err := db.RegisterHost(ctx, &models.Host{ID: otherID, Name: "other", Hostname: "other.local", Status: "online"}); err != nil {
		t.Fatalf("register other: %v", err)
	}

	cmdA, _ := db.CreateRemoteCommand(ctx, testHostID, "docker", "stop", "svc", "{}", "tester", nil)
	cmdB, _ := db.CreateRemoteCommand(ctx, otherID, "docker", "stop", "svc", "{}", "tester", nil)

	// Both move to 'running' via the normal claim path.
	if _, err := db.ClaimPendingRemoteCommands(ctx, testHostID); err != nil {
		t.Fatalf("claim A: %v", err)
	}
	if _, err := db.ClaimPendingRemoteCommands(ctx, otherID); err != nil {
		t.Fatalf("claim B: %v", err)
	}

	// Only the first host reconnects.
	if err := db.FailRunningCommandsOnAgentReconnect(ctx, testHostID); err != nil {
		t.Fatalf("fail running: %v", err)
	}

	a, _ := db.GetRemoteCommandByID(ctx, cmdA.ID)
	b, _ := db.GetRemoteCommandByID(ctx, cmdB.ID)
	if a.Status != "failed" {
		t.Errorf("cmdA must be failed, got %q", a.Status)
	}
	if b.Status != "running" {
		t.Errorf("cmdB on unrelated host must remain running, got %q", b.Status)
	}
}

func TestRemoteCommand_CancelPendingOnlyBeforeClaim(t *testing.T) {
	db := testutil.NewPostgresDB(t)
	seedTestHost(t, db)
	ctx := context.Background()

	pending, err := db.CreateRemoteCommand(ctx, testHostID, "discovery", "port_scan", "", "{}", "alice", nil)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	ok, err := db.CancelPendingRemoteCommand(ctx, pending.ID, "cancelled")
	if err != nil || !ok {
		t.Fatalf("cancel pending: ok=%v err=%v", ok, err)
	}
	got, err := db.GetRemoteCommandByID(ctx, pending.ID)
	if err != nil || got.Status != "failed" || got.Output != "cancelled" || got.EndedAt == nil {
		t.Fatalf("cancelled row = %+v (%v)", got, err)
	}
	if claimed, _ := db.ClaimPendingRemoteCommands(ctx, testHostID); len(claimed) != 0 {
		t.Fatalf("a cancelled command must not be claimed: %+v", claimed)
	}

	running, err := db.CreateRemoteCommand(ctx, testHostID, "discovery", "port_scan", "", "{}", "alice", nil)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if _, err := db.ClaimPendingRemoteCommands(ctx, testHostID); err != nil {
		t.Fatalf("claim: %v", err)
	}
	ok, err = db.CancelPendingRemoteCommand(ctx, running.ID, "cancelled")
	if err != nil || ok {
		t.Fatalf("a claimed command must not be cancelled here: ok=%v err=%v", ok, err)
	}
}

// A running command whose result was lost stays fresh through the reports of its
// agent: only its age ends it. A command waiting behind an older one must not be
// taken for lost.
func TestFailOverdueCommands(t *testing.T) {
	type seeded struct {
		module, action, status string
		startedAgo, endedAgo   string // PostgreSQL intervals
		want                   string
	}
	for name, commands := range map[string][]seeded{
		"agent update within its limit": {{module: "agent", action: "update", startedAgo: "10 minutes", want: "running"}},
		"agent update past its limit":   {{module: "agent", action: "update", startedAgo: "20 minutes", want: "failed"}},
		"command within its limit":      {{module: "apt", action: "upgrade", startedAgo: "50 minutes", want: "running"}},
		"command past its limit":        {{module: "apt", action: "upgrade", startedAgo: "70 minutes", want: "failed"}},
		"long restic backup":            {{module: "restic", action: "run_backup", startedAgo: "20 hours", want: "running"}},
		"endless restic backup":         {{module: "restic", action: "run_backup", startedAgo: "26 hours", want: "failed"}},
		"queued behind a long backup": {
			{module: "restic", action: "run_backup", startedAgo: "20 hours", want: "running"},
			{module: "docker", action: "restart", startedAgo: "19 hours", want: "running"},
		},
		"queued in the same batch": {
			{module: "restic", action: "run_backup", startedAgo: "2 hours", want: "running"},
			{module: "apt", action: "upgrade", startedAgo: "2 hours", want: "running"},
		},
		"just freed by the command ahead": {
			{module: "restic", action: "run_backup", status: "completed", startedAgo: "20 hours", endedAgo: "5 minutes", want: "completed"},
			{module: "docker", action: "restart", startedAgo: "19 hours", want: "running"},
		},
		"lost long after the command ahead ended": {
			{module: "apt", action: "update", status: "completed", startedAgo: "3 days", endedAgo: "3 days", want: "completed"},
			{module: "agent", action: "update", startedAgo: "2 days", want: "failed"},
		},
		"two lost commands": {
			{module: "agent", action: "update", startedAgo: "2 days", want: "failed"},
			{module: "docker", action: "restart", startedAgo: "1 day", want: "failed"},
		},
		"a younger command holds nothing back": {
			{module: "agent", action: "update", startedAgo: "2 days", want: "failed"},
			{module: "docker", action: "restart", startedAgo: "1 minute", want: "running"},
		},
		"pending command is left to the stalled cleanup": {{module: "apt", action: "update", status: "pending", startedAgo: "2 days", want: "pending"}},
	} {
		t.Run(name, func(t *testing.T) {
			db := testutil.NewPostgresDB(t)
			seedTestHost(t, db)
			ctx := context.Background()

			// One clock for all rows: commands of a batch share their start.
			now := time.Now()
			ids := make([]string, len(commands))
			for i, c := range commands {
				cmd, err := db.CreateRemoteCommand(ctx, testHostID, c.module, c.action, "", "{}", "tester", nil)
				if err != nil {
					t.Fatalf("create: %v", err)
				}
				ids[i] = cmd.ID
				status := c.status
				if status == "" {
					status = "running"
				}
				var endedAgo any
				if c.endedAgo != "" {
					endedAgo = c.endedAgo
				}
				testutil.MustQuery(t, db,
					`UPDATE remote_commands
					 SET status = $1, started_at = $5::timestamptz - $2::interval,
					     ended_at = $5::timestamptz - $3::interval, last_activity_at = NOW()
					 WHERE id = $4`, status, c.startedAgo, endedAgo, cmd.ID, now)
			}

			if err := db.FailOverdueCommands(ctx, testHostID); err != nil {
				t.Fatalf("fail overdue: %v", err)
			}

			for i, c := range commands {
				got, err := db.GetRemoteCommandByID(ctx, ids[i])
				if err != nil {
					t.Fatalf("fetch: %v", err)
				}
				if got.Status != c.want {
					t.Errorf("%s %s: status = %q, want %q", c.module, c.action, got.Status, c.want)
				}
			}
		})
	}
}

func TestFailOverdueCommands_ClosesTheAuditLogAndSparesOtherHosts(t *testing.T) {
	db := testutil.NewPostgresDB(t)
	seedTestHost(t, db)
	ctx := context.Background()
	if err := db.RegisterHost(ctx, &models.Host{ID: "host-other", Name: "other", Hostname: "other.local", Status: "online"}); err != nil {
		t.Fatalf("register other: %v", err)
	}
	auditID, err := db.CreateAuditLog(ctx, "tester", "agent_update", testHostID, "127.0.0.1", "test", "pending")
	if err != nil {
		t.Fatalf("create audit: %v", err)
	}
	mine, err := db.CreateRemoteCommand(ctx, testHostID, "agent", "update", "", "{}", "tester", &auditID)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	other, err := db.CreateRemoteCommand(ctx, "host-other", "agent", "update", "", "{}", "tester", nil)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	testutil.MustQuery(t, db,
		`UPDATE remote_commands SET status = 'running', started_at = NOW() - INTERVAL '2 days' WHERE id IN ($1, $2)`,
		mine.ID, other.ID)

	if err := db.FailOverdueCommands(ctx, testHostID); err != nil {
		t.Fatalf("fail overdue: %v", err)
	}

	got, err := db.GetRemoteCommandByID(ctx, mine.ID)
	if err != nil || got.Status != "failed" || got.Output == "" || got.EndedAt == nil {
		t.Fatalf("overdue row = %+v (%v)", got, err)
	}
	var status, details string
	if err := db.QueryRow(ctx, `SELECT status, details FROM audit_logs WHERE id = $1`, auditID).Scan(&status, &details); err != nil {
		t.Fatalf("scan audit: %v", err)
	}
	if status != "failed" || details != got.Output {
		t.Errorf("audit = %q %q, want failed %q", status, details, got.Output)
	}
	if untouched, _ := db.GetRemoteCommandByID(ctx, other.ID); untouched.Status != "running" {
		t.Errorf("command of another host = %q, want running", untouched.Status)
	}
}
