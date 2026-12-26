package uptime

import (
	"context"
	"testing"
	"time"

	"github.com/serversupervisor/server/internal/models"
)

func newBoardService(repo *fakeRepo, now *time.Time) *Service {
	svc := NewService(repo)
	svc.now = func() time.Time { return *now }
	return svc
}

func TestBoard_PlacesCountsAndWeighsLatency(t *testing.T) {
	fast, slow := 10.0, 100.0
	repo := &fakeRepo{
		listProbe: []models.UptimeProbe{{ID: "p", SLOTarget: 99.9}, {ID: "new", SLOTarget: 99.9}},
		slots: []models.UptimeSlotCount{
			{ProbeID: "p", Slot: 0, TotalChecks: 30, UpChecks: 30, AvgLatencyMs: &fast},
			{ProbeID: "p", Slot: 47, TotalChecks: 20, UpChecks: 10, AvgLatencyMs: &slow},
			{ProbeID: "p", Slot: 48, TotalChecks: 1}, // recorded after the board's clock
		},
		daily: []models.UptimeDailyCount{count("p", 0, 10, 5), count("p", -29, 10, 10), count("p", -89, 20, 20)},
	}
	now := slaToday
	board, err := newBoardService(repo, &now).Board(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	// 15:30 opens the last half hour, so the first of the 48 starts at 16:00 the day before.
	if want := time.Date(2026, 11, 24, 16, 0, 0, 0, time.UTC); !board.SlotStart.Equal(want) || !repo.slotSince.Equal(want) {
		t.Fatalf("slot start = %v (queried %v), want %v", board.SlotStart, repo.slotSince, want)
	}
	p := board.Probes[0]
	if len(p.Slots) != 48 || len(p.Days) != 90 {
		t.Fatalf("got %d slots and %d days", len(p.Slots), len(p.Days))
	}
	approx(t, "first slot", p.Slots[0], 100)
	approx(t, "last slot", p.Slots[47], 50)
	approx(t, "24h", p.UptimePercent24h, 80)
	approx(t, "latency", p.AvgLatencyMs24h, 32.5)
	approx(t, "oldest day", p.Days[0], 100)
	approx(t, "today", p.Days[89], 50)
	approx(t, "30d", p.UptimePercent30d, 75)
	approx(t, "90d", p.UptimePercent90d, 87.5)
	if p.Slots[1] != nil || p.Days[1] != nil {
		t.Fatal("a period without checks must stay unknown")
	}
	if n := board.Probes[1]; n.UptimePercent24h != nil || n.AvgLatencyMs24h != nil || n.UptimePercent90d != nil {
		t.Fatalf("a probe never checked has no figures, got %+v", n)
	}
}

func TestBoard_OngoingOutageKeepsItsRealStart(t *testing.T) {
	now := slaToday
	began, resolved := now.AddDate(0, 0, -12), now.Add(-time.Hour)
	repo := &fakeRepo{
		listProbe: []models.UptimeProbe{{ID: "old"}, {ID: "back"}},
		downSince: map[string]time.Time{"old": began},
		periods: []models.UptimeDownPeriod{
			{ProbeID: "back", StartedAt: now.Add(-2 * time.Hour), ResolvedAt: &resolved},
			{ProbeID: "old", StartedAt: now.AddDate(0, 0, -7)},
		},
	}
	board, err := newBoardService(repo, &now).Board(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !board.Outages[1].StartedAt.Equal(began) || !board.Probes[0].DownSince.Equal(began) {
		t.Fatalf("ongoing outage starts at %v, want %v", board.Outages[1].StartedAt, began)
	}
	if !board.Outages[0].StartedAt.Equal(now.Add(-2*time.Hour)) || board.Probes[1].DownSince != nil {
		t.Fatalf("a resolved outage must be left as it is, got %+v", board.Outages[0])
	}
}

func TestBoard_IsSharedForAShortWhile(t *testing.T) {
	repo := &fakeRepo{}
	now := slaToday
	svc := newBoardService(repo, &now)
	for _, step := range []struct {
		after time.Duration
		calls int
	}{{0, 1}, {14 * time.Second, 1}, {time.Second, 2}} {
		now = now.Add(step.after)
		if _, err := svc.Board(context.Background()); err != nil {
			t.Fatal(err)
		}
		if repo.listCalls != step.calls {
			t.Fatalf("after %v: %d reads, want %d", step.after, repo.listCalls, step.calls)
		}
	}
}
