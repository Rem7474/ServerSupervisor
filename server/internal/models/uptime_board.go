package models

import "time"

// UptimeSlotCount is one probe's check counts for one fixed-width time slot.
type UptimeSlotCount struct {
	ProbeID     string `json:"-"`
	Slot        int    `json:"-"` // 0 = oldest
	TotalChecks int    `json:"-"`
	UpChecks    int    `json:"-"`
	// AvgLatencyMs covers the successful checks, nil without any.
	AvgLatencyMs *float64 `json:"-"`
}

// UptimeBoardProbe is one probe with everything the monitoring board shows
// of it. Percentages are nil where no check ran.
type UptimeBoardProbe struct {
	Probe UptimeProbe `json:"probe"`
	// DownSince is the first failed check of the ongoing outage, nil when the
	// probe is not down or its start is older than the kept results.
	DownSince        *time.Time `json:"down_since"`
	UptimePercent24h *float64   `json:"uptime_percent_24h"`
	AvgLatencyMs24h  *float64   `json:"avg_latency_ms_24h"`
	UptimePercent30d *float64   `json:"uptime_percent_30d"`
	UptimePercent90d *float64   `json:"uptime_percent_90d"`
	// Slots is the last 24 hours and Days the last 90 UTC days, both oldest
	// first and ending now.
	Slots []*float64 `json:"slots"`
	Days  []*float64 `json:"days"`
}

// UptimeBoardOutage is a run of consecutive failed checks of one probe.
type UptimeBoardOutage struct {
	ProbeID    string     `json:"probe_id"`
	StartedAt  time.Time  `json:"started_at"`
	ResolvedAt *time.Time `json:"resolved_at"`
}

// UptimeBoard is the response of GET /uptime/board: every probe at once, for
// the signed-in counterpart of the public status page.
type UptimeBoard struct {
	GeneratedAt time.Time          `json:"generated_at"`
	SlotStart   time.Time          `json:"slot_start"` // start of the first slot
	SlotMinutes int                `json:"slot_minutes"`
	Probes      []UptimeBoardProbe `json:"probes"`
	// Outages of the last 7 days, newest first.
	Outages []UptimeBoardOutage `json:"outages"`
}
