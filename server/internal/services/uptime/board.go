package uptime

import (
	"context"
	"time"

	"github.com/serversupervisor/server/internal/models"
)

const (
	boardSlot        = 30 * time.Minute
	boardSlots       = 48
	boardDays        = 90
	boardOutageDays  = 7
	boardMaxOutages  = 60
	boardCacheTTL    = 15 * time.Second
	boardMonthWindow = 30
)

// Board returns every probe with its recent availability, and the recent
// outages. It is meant to stay open on a screen, possibly several: the result
// is shared for boardCacheTTL and must be treated as read-only.
func (s *Service) Board(ctx context.Context) (*models.UptimeBoard, error) {
	s.boardMu.Lock()
	defer s.boardMu.Unlock()
	now := s.now().UTC()
	if s.board != nil && now.Sub(s.board.GeneratedAt) < boardCacheTTL {
		return s.board, nil
	}
	board, err := s.buildBoard(ctx, now)
	if err != nil {
		return nil, err
	}
	s.board = board
	return board, nil
}

func (s *Service) buildBoard(ctx context.Context, now time.Time) (*models.UptimeBoard, error) {
	probes, err := s.repo.ListUptimeProbes(ctx)
	if err != nil {
		return nil, err
	}
	slotStart := now.Truncate(boardSlot).Add(-(boardSlots - 1) * boardSlot)
	board := &models.UptimeBoard{
		GeneratedAt: now,
		SlotStart:   slotStart,
		SlotMinutes: int(boardSlot / time.Minute),
		Probes:      make([]models.UptimeBoardProbe, 0, len(probes)),
		Outages:     []models.UptimeBoardOutage{},
	}
	if len(probes) == 0 {
		return board, nil
	}

	ids := make([]string, len(probes))
	for i, p := range probes {
		ids[i] = p.ID
	}
	slots, err := s.repo.GetUptimeSlotCounts(ctx, ids, slotStart, boardSlot)
	if err != nil {
		return nil, err
	}
	days, err := s.repo.GetUptimeDailyCounts(ctx, ids, boardDays)
	if err != nil {
		return nil, err
	}
	downSince, err := s.repo.GetUptimeDownSince(ctx)
	if err != nil {
		return nil, err
	}
	periods, err := s.repo.ListUptimeDownPeriods(ctx, ids, now.AddDate(0, 0, -boardOutageDays), boardMaxOutages)
	if err != nil {
		return nil, err
	}

	slotsByProbe := map[string][]models.UptimeSlotCount{}
	for _, c := range slots {
		slotsByProbe[c.ProbeID] = append(slotsByProbe[c.ProbeID], c)
	}
	daysByProbe := map[string][]models.UptimeDailyCount{}
	for _, c := range days {
		daysByProbe[c.ProbeID] = append(daysByProbe[c.ProbeID], c)
	}
	for _, p := range probes {
		board.Probes = append(board.Probes, boardProbe(p, slotsByProbe[p.ID], daysByProbe[p.ID], downSince, now))
	}
	for _, d := range periods {
		o := models.UptimeBoardOutage{ProbeID: d.ProbeID, StartedAt: d.StartedAt.UTC(), ResolvedAt: d.ResolvedAt}
		// The periods only see the last days: an outage that began before is
		// given its real start.
		if since, ok := downSince[d.ProbeID]; ok && o.ResolvedAt == nil {
			o.StartedAt = since.UTC()
		}
		board.Outages = append(board.Outages, o)
	}
	return board, nil
}

func boardProbe(p models.UptimeProbe, slots []models.UptimeSlotCount, days []models.UptimeDailyCount, downSince map[string]time.Time, now time.Time) models.UptimeBoardProbe {
	out := models.UptimeBoardProbe{
		Probe: p,
		Slots: make([]*float64, boardSlots),
		Days:  make([]*float64, boardDays),
	}
	if since, ok := downSince[p.ID]; ok {
		since = since.UTC()
		out.DownSince = &since
	}

	var total, up, latencyChecks int
	var latencySum float64
	for _, c := range slots {
		if c.Slot < 0 || c.Slot >= boardSlots {
			continue
		}
		out.Slots[c.Slot] = percent(c.UpChecks, c.TotalChecks)
		total += c.TotalChecks
		up += c.UpChecks
		if c.AvgLatencyMs != nil {
			latencySum += *c.AvgLatencyMs * float64(c.UpChecks)
			latencyChecks += c.UpChecks
		}
	}
	out.UptimePercent24h = percent(up, total)
	if latencyChecks > 0 {
		avg := latencySum / float64(latencyChecks)
		out.AvgLatencyMs24h = &avg
	}

	first := truncateDay(now).AddDate(0, 0, -(boardDays - 1))
	for _, c := range days {
		if i := int(truncateDay(c.Day).Sub(first) / (24 * time.Hour)); i >= 0 && i < boardDays {
			out.Days[i] = percent(c.UpChecks, c.TotalChecks)
		}
	}
	out.UptimePercent30d = ComputeSLAWindow(boardMonthWindow, p.SLOTarget, now, days).UptimePercent
	out.UptimePercent90d = ComputeSLAWindow(boardDays, p.SLOTarget, now, days).UptimePercent
	return out
}

func percent(up, total int) *float64 {
	if total <= 0 {
		return nil
	}
	v := float64(up) * 100 / float64(total)
	return &v
}
