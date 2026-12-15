// Package weblogs is the application/service layer for the web-logs / threats
// views. It owns the CrowdSec ban/unban dispatch, the summary enrichment (top-IP
// geolocation with bounded concurrency + cache, KPI window comparison, threats
// promotion) and the detail reads behind a Repository + Dispatcher port. HTTP
// query parsing/validation stays in the handler.
package weblogs

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/netip"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/serversupervisor/server/internal/apperr"
	"github.com/serversupervisor/server/internal/config"
	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/dispatch"
	"github.com/serversupervisor/server/internal/models"
	"github.com/serversupervisor/server/internal/safego"
	"github.com/serversupervisor/server/internal/threatdetect"
)

// Repository is the data-access port. *database.DB satisfies it structurally.
type Repository interface {
	GetWebLogsSummary(ctx context.Context, since, until time.Time, hostID, source string) (map[string]any, error)
	GetWebLogsThreats(ctx context.Context, since, until time.Time, hostID, source string) (map[string]any, error)
	GetWebLogsTopClientIPs(ctx context.Context, since, until time.Time, hostID, source string, limit int) ([]map[string]any, error)
	GetWebLogsKPIWindow(ctx context.Context, since, until time.Time, hostID, source string) (map[string]any, error)
	GetIPTimeline(ctx context.Context, ip string, since, until time.Time, hostID string, limit int) ([]models.WebLogIPTimelineRow, error)
	GetDomainDetails(ctx context.Context, domain string, since, until time.Time, hostID, source string, filter database.DomainDetailsFilter, limit, offset int) (map[string]any, error)
	GetWebLogsTimeseries(ctx context.Context, since, until time.Time, hostID, source, bucket string) ([]map[string]any, error)
	GetWebLogsLive(ctx context.Context, hostID, source string, limit int) ([]map[string]any, error)
}

// Dispatcher is the agent-command port. *dispatch.Dispatcher satisfies it.
type Dispatcher interface {
	Create(ctx context.Context, req dispatch.Request) (*dispatch.Result, error)
}

// Service holds the web-logs use-cases.
type Service struct {
	repo       Repository
	dispatcher Dispatcher
	cfg        *config.Config
	summaries  *summaryCache
}

func NewService(repo Repository, dispatcher Dispatcher, cfg *config.Config) *Service {
	return &Service{repo: repo, dispatcher: dispatcher, cfg: cfg, summaries: newSummaryCache()}
}

// weightsFromConfig copies the admin-tunable threat-scoring coefficients out
// of the flat *config.Config fields (kept flat to match every other Config
// field, and settings-overridable via the same OverrideFromDB path) into the
// threatdetect.Weights shape Score expects.
func weightsFromConfig(cfg *config.Config) threatdetect.Weights {
	if cfg == nil {
		return threatdetect.DefaultWeights()
	}
	return threatdetect.Weights{
		CategoryWordPress:        cfg.ThreatWeightWordPress,
		CategoryAdminPanel:       cfg.ThreatWeightAdminPanel,
		CategoryPathTraversal:    cfg.ThreatWeightPathTraversal,
		CategoryKnownScanner:     cfg.ThreatWeightKnownScanner,
		CategorySuspiciousMethod: cfg.ThreatWeightSuspiciousMethod,
		Status2xxMultiplier:      cfg.ThreatWeightStatus2xx,
		Status3xxMultiplier:      cfg.ThreatWeightStatus3xx,
		Status404Multiplier:      cfg.ThreatWeightStatus404,
		Status4xxOtherMultiplier: cfg.ThreatWeightStatus4xxOther,
		Status5xxMultiplier:      cfg.ThreatWeightStatus5xx,
		BreadthWeight:            cfg.ThreatWeightBreadth,
		HitsWeight:               cfg.ThreatWeightHits,
		ThresholdMedium:          cfg.ThreatThresholdMedium,
		ThresholdHigh:            cfg.ThreatThresholdHigh,
		ThresholdCritical:        cfg.ThreatThresholdCritical,
	}
}

// applyThreatScoring computes each top-IP's threat_score/level from the raw
// category/status breakdown fillWebLogsThreats attached, using the admin's
// configurable Weights, then re-ranks by score — the repository only
// pre-filters by raw hit count — and caps the list at 25, matching the
// pre-existing BotView contract.
func (s *Service) applyThreatScoring(threats map[string]any) {
	rawIPs, ok := threats["top_ips"].([]map[string]any)
	if !ok {
		return
	}
	w := weightsFromConfig(s.cfg)
	for _, ip := range rawIPs {
		hits := anyToInt64(ip["hits"])
		uniquePaths := anyToInt64(ip["unique_paths"])
		cat, _ := ip["_category_counts"].(threatdetect.CategoryCounts)
		st, _ := ip["_status_counts"].(threatdetect.StatusCounts)
		score, level := threatdetect.Score(hits, uniquePaths, cat, st, w)
		ip["threat_score"] = score
		ip["level"] = level
		delete(ip, "_category_counts")
		delete(ip, "_status_counts")
	}
	sort.Slice(rawIPs, func(i, j int) bool {
		return toFloat(rawIPs[i]["threat_score"]) > toFloat(rawIPs[j]["threat_score"])
	})
	if len(rawIPs) > 25 {
		rawIPs = rawIPs[:25]
	}
	threats["top_ips"] = rawIPs
}

// BlockIP validates the IP + duration and dispatches a CrowdSec ban, returning
// the queued command id.
func (s *Service) BlockIP(ctx context.Context, hostID, ip, duration, username, clientIP string) (string, error) {
	if _, err := netip.ParseAddr(ip); err != nil {
		return "", apperr.Validation("invalid IP address")
	}
	if _, err := time.ParseDuration(duration); err != nil {
		return "", apperr.Validation("invalid duration (exemples: 1h, 4h, 24h, 168h)")
	}
	r, err := s.dispatcher.Create(ctx, dispatch.Request{
		HostID:      hostID,
		Module:      "crowdsec",
		Action:      "ban",
		Target:      ip,
		Payload:     fmt.Sprintf(`{"duration":%q}`, duration),
		TriggeredBy: username,
		Audit: &dispatch.AuditLogRequest{
			Username:  username,
			Action:    "crowdsec_ban",
			HostID:    hostID,
			IPAddress: clientIP,
			Details:   fmt.Sprintf(`{"ip":%q,"duration":%q}`, ip, duration),
		},
	})
	if err != nil {
		return "", err
	}
	return r.Command.ID, nil
}

// UnblockIP validates the IP and dispatches a CrowdSec unban.
func (s *Service) UnblockIP(ctx context.Context, hostID, ip, username, clientIP string) (string, error) {
	if _, err := netip.ParseAddr(ip); err != nil {
		return "", apperr.Validation("invalid IP address")
	}
	r, err := s.dispatcher.Create(ctx, dispatch.Request{
		HostID:      hostID,
		Module:      "crowdsec",
		Action:      "unban",
		Target:      ip,
		Payload:     "{}",
		TriggeredBy: username,
		Audit: &dispatch.AuditLogRequest{
			Username:  username,
			Action:    "crowdsec_unban",
			HostID:    hostID,
			IPAddress: clientIP,
			Details:   fmt.Sprintf(`{"ip":"%s"}`, ip),
		},
	})
	if err != nil {
		return "", err
	}
	return r.Command.ID, nil
}

// SummaryResult is the enriched web-logs summary for a period.
type SummaryResult struct {
	Since   time.Time
	Traffic any
	Threats any
	Compare map[string]any
}

// Summary aggregates the web-logs summary over a period and enriches it with
// top-IP geolocation and a current-vs-previous KPI comparison.
//
// scope == "threats" returns only the threats block: it skips the unindexed
// traffic aggregates, the top-IP geolocation HTTP fan-out and the compare KPI
// windows. The threats-only consumer (BotView) reads only summary.threats, so
// this keeps that page responsive on large windows where the full summary would
// otherwise time out.
//
// Results are cached for summaryTTL and shared between concurrent callers; the
// returned value must not be modified.
func (s *Service) Summary(ctx context.Context, since, until time.Time, hostID, source, scope string) (*SummaryResult, error) {
	key := summaryKey{since: quantize(since), until: quantize(until), host: hostID, src: source, scp: scope}
	return s.summaries.get(ctx, key, func(ctx context.Context) (*SummaryResult, error) {
		return s.computeSummary(ctx, since, until, hostID, source, scope)
	})
}

func (s *Service) computeSummary(ctx context.Context, since, until time.Time, hostID, source, scope string) (*SummaryResult, error) {
	if scope == "threats" {
		threats, err := s.repo.GetWebLogsThreats(ctx, since, until, hostID, source)
		if err != nil {
			return nil, err
		}
		s.applyThreatScoring(threats)
		// No traffic block in this scope; promote only applies the crowdsec bump.
		promoteBlockedIntoThreats(map[string]any{"threats": threats}, threats)
		// Same geoloc helper the "full" scope uses for its traffic map, run
		// inline here instead of in a goroutine: applyThreatScoring already
		// capped top_ips at 25 (vs. 120 for traffic), so this is a fraction of
		// the fan-out the full scope already accepts, bounded by the same
		// 4-worker/2s-timeout/24h-cache resolveIPsWithContext.
		if ips, ok := threats["top_ips"].([]map[string]any); ok {
			threats["country_distribution"] = countryDistribution(ips)
		}
		return &SummaryResult{Since: since, Threats: threats}, nil
	}

	// The summary, top-IP geolocation and the two KPI windows are independent
	// reads over the same table/window — running them sequentially was one of
	// the compounding causes of the dashboard's request timeout on top of
	// GetWebLogsSummary's own internal fan-out. None of these needs another's
	// result (the top-IP block only writes into the summary's traffic map
	// afterward), so they run concurrently and are joined below.
	var (
		wg                      sync.WaitGroup
		mu                      sync.Mutex
		firstErr                error
		summary                 map[string]any
		topIPs                  []map[string]any
		countryDist             []map[string]any
		currentKPI, previousKPI map[string]any
	)
	setErr := func(err error) {
		if err == nil {
			return
		}
		mu.Lock()
		if firstErr == nil {
			firstErr = err
		}
		mu.Unlock()
	}
	// The KPI compare windows need concrete timestamps on both ends, unlike
	// the "open ended" until=zero the other three reads happily accept — in
	// period mode (until zero) "now" is the implicit upper bound anyway
	// (rows keep arriving up to it), so use it explicitly here; in a custom
	// range, until is already concrete. Either way, "previous" is simply the
	// same-length window immediately preceding "since" — this generalizes
	// unchanged to a custom range with no extra logic.
	effectiveUntil := until
	if effectiveUntil.IsZero() {
		effectiveUntil = time.Now().UTC()
	}
	previousSince := since.Add(-effectiveUntil.Sub(since))
	previousUntil := since

	wg.Add(4)
	go func() {
		defer wg.Done()
		defer safego.Recover(ctx, "weblogs.Summary.summary")
		sm, err := s.repo.GetWebLogsSummary(ctx, since, until, hostID, source)
		if err != nil {
			setErr(err)
			return
		}
		summary = sm
	}()
	go func() {
		defer wg.Done()
		defer safego.Recover(ctx, "weblogs.Summary.topIPs")
		// Best-effort, matching the pre-existing "if err == nil" behavior: a
		// failure here just skips the top-IP/country enrichment.
		ips, err := s.repo.GetWebLogsTopClientIPs(ctx, since, until, hostID, source, 120)
		if err != nil {
			return
		}
		topIPs = ips
		countryDist = countryDistribution(ips)
	}()
	go func() {
		defer wg.Done()
		defer safego.Recover(ctx, "weblogs.Summary.currentKPI")
		kpi, err := s.repo.GetWebLogsKPIWindow(ctx, since, effectiveUntil, hostID, source)
		if err != nil {
			setErr(err)
			return
		}
		currentKPI = kpi
	}()
	go func() {
		defer wg.Done()
		defer safego.Recover(ctx, "weblogs.Summary.previousKPI")
		kpi, err := s.repo.GetWebLogsKPIWindow(ctx, previousSince, previousUntil, hostID, source)
		if err != nil {
			setErr(err)
			return
		}
		previousKPI = kpi
	}()
	wg.Wait()
	if firstErr != nil {
		return nil, firstErr
	}

	if traffic, ok := summary["traffic"].(map[string]any); ok && topIPs != nil {
		traffic["top_client_ips"] = topIPs
		traffic["country_distribution"] = countryDist
	}

	compare := map[string]any{
		"current":  currentKPI,
		"previous": previousKPI,
		"delta_percent": map[string]any{
			"total_requests": deltaPercent(toFloat(currentKPI["total_requests"]), toFloat(previousKPI["total_requests"])),
			"total_bytes":    deltaPercent(toFloat(currentKPI["total_bytes"]), toFloat(previousKPI["total_bytes"])),
			"ratio_5xx":      deltaPercent(toFloat(currentKPI["ratio_5xx"]), toFloat(previousKPI["ratio_5xx"])),
			"suspicious_ips": deltaPercent(toFloat(currentKPI["suspicious_ips"]), toFloat(previousKPI["suspicious_ips"])),
		},
	}

	threats := summary["threats"]
	if threatsMap, ok := threats.(map[string]any); ok {
		s.applyThreatScoring(threatsMap)
	}
	promoteBlockedIntoThreats(summary, threats)

	return &SummaryResult{Since: since, Traffic: summary["traffic"], Threats: threats, Compare: compare}, nil
}

// IPTimeline returns the request timeline for an IP.
func (s *Service) IPTimeline(ctx context.Context, ip string, since, until time.Time, hostID string, limit int) ([]models.WebLogIPTimelineRow, error) {
	return s.repo.GetIPTimeline(ctx, ip, since, until, hostID, limit)
}

// DomainDetails returns aggregated details for a domain.
func (s *Service) DomainDetails(ctx context.Context, domain string, since, until time.Time, hostID, source string, filter database.DomainDetailsFilter, limit, offset int) (map[string]any, error) {
	return s.repo.GetDomainDetails(ctx, domain, since, until, hostID, source, filter, limit, offset)
}

// Timeseries returns bucketed web-log counts.
func (s *Service) Timeseries(ctx context.Context, since, until time.Time, hostID, source, bucket string) ([]map[string]any, error) {
	return s.repo.GetWebLogsTimeseries(ctx, since, until, hostID, source, bucket)
}

// Live returns the most recent web-log entries.
func (s *Service) Live(ctx context.Context, hostID, source string, limit int) ([]map[string]any, error) {
	return s.repo.GetWebLogsLive(ctx, hostID, source, limit)
}

// promoteBlockedIntoThreats copies blocked_ips/blocked_requests/blocked_ratio
// from traffic into threats so the BotView can read them without the traffic
// section, and promotes crowdsec_blocked_ips when it exceeds the web-log count.
func promoteBlockedIntoThreats(summary map[string]any, threats any) {
	threatsMap, ok := threats.(map[string]any)
	if !ok {
		return
	}
	if trafficMap, ok := summary["traffic"].(map[string]any); ok {
		for _, k := range []string{"blocked_ips", "blocked_requests", "blocked_ratio"} {
			if v, exists := trafficMap[k]; exists {
				threatsMap[k] = v
			}
		}
	}
	if csBlocked, ok := threatsMap["crowdsec_blocked_ips"].(int64); ok && csBlocked > 0 {
		if csBlocked > anyToInt64(threatsMap["blocked_ips"]) {
			threatsMap["blocked_ips"] = csBlocked
		}
	}
}

// countryDistribution resolves the top IPs to countries and returns a list sorted
// by hits descending.
func countryDistribution(topIPs []map[string]any) []map[string]any {
	countryHits, countryCodes := resolveIPsWithContext(topIPs)
	dist := make([]map[string]any, 0, len(countryHits))
	for country, hits := range countryHits {
		dist = append(dist, map[string]any{
			"country":      country,
			"country_code": countryCodes[country],
			"hits":         hits,
		})
	}
	for i := 0; i < len(dist); i++ {
		for j := i + 1; j < len(dist); j++ {
			if anyToInt64(dist[j]["hits"]) > anyToInt64(dist[i]["hits"]) {
				dist[i], dist[j] = dist[j], dist[i]
			}
		}
	}
	return dist
}

func toFloat(v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case int64:
		return float64(x)
	case int:
		return float64(x)
	default:
		return 0
	}
}

func deltaPercent(current, previous float64) any {
	if previous == 0 {
		if current == 0 {
			return float64(0)
		}
		return nil
	}
	return ((current - previous) / previous) * 100
}

func anyToInt64(v any) int64 {
	switch n := v.(type) {
	case int64:
		return n
	case int:
		return int64(n)
	case float64:
		return int64(n)
	default:
		return 0
	}
}

func anyToString(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

func isPrivateOrLocalIP(ip string) bool {
	addr, err := netip.ParseAddr(ip)
	if err != nil {
		return true
	}
	return addr.IsLoopback() || addr.IsPrivate() || addr.IsLinkLocalUnicast() || addr.IsUnspecified()
}

type ipCountryInfo struct {
	Country     string
	CountryCode string
	UpdatedAt   time.Time
}

var (
	ipCountryCache   = map[string]ipCountryInfo{}
	ipCountryCacheMu sync.RWMutex
)

// resolveIPsWithContext resolves IPs to countries with bounded concurrency (4
// workers), returning aggregated country hits + codes.
func resolveIPsWithContext(topIPs []map[string]any) (map[string]int64, map[string]string) {
	countryHits := make(map[string]int64)
	countryCodes := make(map[string]string)
	var mu sync.Mutex

	const concurrency = 4
	jobs := make(chan map[string]any, concurrency)
	var wg sync.WaitGroup
	for w := 0; w < concurrency; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer safego.Recover(context.Background(), "weblogs.resolveIPsWithContext")
			for row := range jobs {
				ip := strings.TrimSpace(anyToString(row["ip"]))
				hits := anyToInt64(row["hits"])
				if ip == "" || hits <= 0 {
					continue
				}
				country, code := resolveCountryForIP(ip)
				if country == "" {
					country = "Unknown"
				}
				if code == "" {
					code = "--"
				}
				mu.Lock()
				countryHits[country] += hits
				countryCodes[country] = code
				mu.Unlock()
			}
		}()
	}
	for _, row := range topIPs {
		jobs <- row
	}
	close(jobs)
	wg.Wait()
	return countryHits, countryCodes
}

func resolveCountryForIP(ip string) (string, string) {
	ip = strings.TrimSpace(ip)
	if ip == "" {
		return "Unknown", "--"
	}
	if isPrivateOrLocalIP(ip) {
		return "Local / Private", "LAN"
	}

	now := time.Now().UTC()
	ipCountryCacheMu.RLock()
	if cached, ok := ipCountryCache[ip]; ok && now.Sub(cached.UpdatedAt) < 24*time.Hour {
		ipCountryCacheMu.RUnlock()
		return cached.Country, cached.CountryCode
	}
	ipCountryCacheMu.RUnlock()

	client := &http.Client{Timeout: 2 * time.Second}
	req, err := http.NewRequest(http.MethodGet, "https://ipwho.is/"+ip+"?fields=success,country,country_code", nil)
	if err != nil {
		return "Unknown", "--"
	}
	resp, err := client.Do(req)
	if err != nil {
		return "Unknown", "--"
	}
	defer func() { _ = resp.Body.Close() }()

	var payload struct {
		Success     bool   `json:"success"`
		Country     string `json:"country"`
		CountryCode string `json:"country_code"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil || !payload.Success {
		return "Unknown", "--"
	}

	country := strings.TrimSpace(payload.Country)
	if country == "" {
		country = "Unknown"
	}
	code := strings.ToUpper(strings.TrimSpace(payload.CountryCode))
	if code == "" {
		code = "--"
	}

	ipCountryCacheMu.Lock()
	ipCountryCache[ip] = ipCountryInfo{Country: country, CountryCode: code, UpdatedAt: now}
	ipCountryCacheMu.Unlock()
	return country, code
}
