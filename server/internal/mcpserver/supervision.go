package mcpserver

import (
	"context"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/serversupervisor/server/internal/apperr"
	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/hostscope"
	"github.com/serversupervisor/server/internal/models"
)

// maxUPSEvents is the longest page the UPS history gives.
const maxUPSEvents = 200

// Hosts reads the state of the machines.
type Hosts interface {
	GetAllHosts(ctx context.Context) ([]models.Host, error)
	GetLatestMetricsAll(ctx context.Context) (map[string]*models.SystemMetrics, error)
	GetRootDiskPercentAll(ctx context.Context) map[string]float64
	GetLatestDiskMetrics(ctx context.Context, hostID string) ([]models.DiskMetrics, error)
	ListProxmoxGuestLinks(ctx context.Context, status string) ([]models.ProxmoxGuestLink, error)
	ListProxmoxGuests(ctx context.Context, connectionID, guestType, status string) ([]models.ProxmoxGuest, error)
}

// Containers reads the Docker containers.
type Containers interface {
	GetAllDockerContainers(ctx context.Context) ([]models.DockerContainer, error)
}

// Alerts reads the incidents.
type Alerts interface {
	SearchAlertIncidents(ctx context.Context, f database.AlertIncidentFilter) ([]database.AlertIncidentView, error)
}

// UPS reads the UPS and their history.
type UPS interface {
	List(ctx context.Context, scope hostscope.Scope) ([]models.UPS, error)
	Events(ctx context.Context, id string, beforeID int64, limit int) ([]models.UPSEvent, error)
}

// Probes reads the availability checks.
type Probes interface {
	ListProbes(ctx context.Context) ([]models.UptimeProbe, error)
}

// Certificates reads the certificate checks.
type Certificates interface {
	ListCerts(ctx context.Context) ([]models.SSLCertificate, error)
}

// --- Hosts ----------------------------------------------------------------

type hostStatesIn struct {
	Status string `json:"status,omitempty" jsonschema:"only machines in this state: online, offline or warning"`
	pageIn
}

type hostStateIn struct {
	HostID string `json:"host_id" jsonschema:"id given by list_host_states"`
}

type hostState struct {
	ID            string     `json:"id"`
	Name          string     `json:"name"`
	Status        string     `json:"status"`
	LastSeen      *time.Time `json:"last_seen"`
	OS            string     `json:"os,omitempty"`
	IP            string     `json:"ip,omitempty"`
	Tags          []string   `json:"tags,omitempty"`
	CPUPercent    *float64   `json:"cpu_percent"`
	MemoryPercent *float64   `json:"memory_percent"`
	RootDisk      *float64   `json:"root_disk_percent"`
	UptimeSec     *uint64    `json:"uptime_sec"`
	// Source is what measures CPU and memory: the agent, or Proxmox for a guest.
	Source     string     `json:"metrics_source,omitempty"`
	MeasuredAt *time.Time `json:"measured_at"`
}

type hostStatesOut struct {
	Hosts      []hostState `json:"hosts"`
	Total      int         `json:"total"`
	NextCursor string      `json:"next_cursor,omitempty"`
}

type disk struct {
	Mount         string    `json:"mount"`
	SizeGB        float64   `json:"size_gb"`
	UsedPercent   float64   `json:"used_percent"`
	InodesPercent float64   `json:"inodes_percent"`
	DaysUntilFull *float64  `json:"days_until_full,omitempty"`
	MeasuredAt    time.Time `json:"measured_at"`
}

type hostStateOut struct {
	Host        hostState `json:"host"`
	Load        []float64 `json:"load_1_5_15,omitempty"`
	Temperature *float64  `json:"cpu_temperature_celsius,omitempty"`
	Disks       []disk    `json:"disks"`
	AgentIssues []string  `json:"agent_issues,omitempty"`
}

func (t *tools) registerHosts(s *mcp.Server) {
	add(s, "list_host_states", "List machine states",
		"Live state of the supervised machines: online or offline, last contact, CPU, memory and root disk use in percent, uptime. "+
			"null means that nothing was measured in the last 30 minutes. For installed versions use list_hosts instead; ids are the same.", t.hostStates)
	add(s, "get_host_state", "Machine state",
		"Live state of one machine with load, CPU temperature, every mounted disk (days_until_full is a forecast from the last 30 days) and the problems its agent reports about itself.", t.hostState)
}

func (t *tools) visibleHosts(ctx context.Context) ([]models.Host, error) {
	hosts, err := t.Hosts.GetAllHosts(ctx)
	if err != nil {
		return nil, err
	}
	return t.scope.Hosts(hosts), nil
}

// visibleHost gives the same answer for a hidden host and for an unknown one.
func (t *tools) visibleHost(ctx context.Context, id string) (*models.Host, error) {
	hosts, err := t.visibleHosts(ctx)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(hosts, func(h models.Host) bool { return h.ID == id })
	if i < 0 {
		return nil, apperr.NotFound("machine not found")
	}
	return &hosts[i], nil
}

// states joins the machines with their measures, as the dashboard does.
func (t *tools) states(ctx context.Context, hosts []models.Host) ([]hostState, map[string]*models.SystemMetrics, error) {
	metrics, err := t.Hosts.GetLatestMetricsAll(ctx)
	if err != nil {
		return nil, nil, err
	}
	links, err := t.Hosts.ListProxmoxGuestLinks(ctx, "confirmed")
	if err != nil {
		return nil, nil, err
	}
	all, err := t.Hosts.ListProxmoxGuests(ctx, "", "", "")
	if err != nil {
		return nil, nil, err
	}
	byID := make(map[string]models.ProxmoxGuest, len(all))
	for _, g := range all {
		byID[g.ID] = g
	}
	guests := make(map[string]models.ProxmoxGuest, len(links))
	for _, l := range links {
		if g := byID[l.GuestID]; l.MetricsSource != "agent" && measured(g) {
			guests[l.HostID] = g
		}
	}
	roots := t.Hosts.GetRootDiskPercentAll(ctx)

	out := make([]hostState, len(hosts))
	for i, h := range hosts {
		s := hostState{ID: h.ID, Name: h.Name, Status: h.Status, OS: h.OS, IP: h.IPAddress, Tags: h.Tags}
		if !h.LastSeen.IsZero() {
			s.LastSeen = &h.LastSeen
		}
		if m := metrics[h.ID]; m != nil {
			if fullSample(m) {
				s.CPUPercent, s.MemoryPercent, s.Source, s.MeasuredAt = &m.CPUUsagePercent, &m.MemoryPercent, "agent", &m.Timestamp
			}
			if m.Uptime > 0 {
				s.UptimeSec = &m.Uptime
			}
		}
		// The agent of such a guest stops measuring CPU and memory.
		if g, ok := guests[h.ID]; ok {
			s.CPUPercent, s.MemoryPercent, s.Source, s.MeasuredAt = percent(g.CPUUsage, 1), share(g.MemUsage, g.MemAlloc), "proxmox", &g.LastSeenAt
		}
		if p, ok := roots[h.ID]; ok {
			s.RootDisk = &p
		}
		out[i] = s
	}
	return out, metrics, nil
}

// fullSample tells whether a reading of an agent measured the machine: when
// Proxmox is the source, the agent only records the uptime, and the rest of the
// row reads as zeros.
func fullSample(m *models.SystemMetrics) bool { return m.MemoryTotal > 0 }

func (t *tools) hostStates(ctx context.Context, in hostStatesIn) (any, error) {
	if err := oneOf("status", in.Status, "online", "offline", "warning"); err != nil {
		return nil, err
	}
	hosts, err := t.visibleHosts(ctx)
	if err != nil {
		return nil, err
	}
	if in.Status != "" {
		hosts = slices.DeleteFunc(slices.Clone(hosts), func(h models.Host) bool { return h.Status != in.Status })
	}
	states, _, err := t.states(ctx, hosts)
	if err != nil {
		return nil, err
	}
	return paginate(states, in.pageIn, func(h hostState) string { return h.ID }, func(page []hostState, next string) any {
		return hostStatesOut{Hosts: page, Total: len(states), NextCursor: next}
	})
}

func (t *tools) hostState(ctx context.Context, in hostStateIn) (any, error) {
	h, err := t.visibleHost(ctx, in.HostID)
	if err != nil {
		return nil, err
	}
	states, metrics, err := t.states(ctx, []models.Host{*h})
	if err != nil {
		return nil, err
	}
	out := hostStateOut{Host: states[0], Disks: []disk{}}
	if m := metrics[h.ID]; m != nil && fullSample(m) {
		out.Load = []float64{m.LoadAvg1, m.LoadAvg5, m.LoadAvg15}
		if m.CPUTemperature > 0 {
			out.Temperature = &m.CPUTemperature
		}
	}
	disks, err := t.Hosts.GetLatestDiskMetrics(ctx, h.ID)
	if err != nil {
		return nil, err
	}
	for _, d := range disks {
		out.Disks = append(out.Disks, disk{
			Mount: d.MountPoint, SizeGB: d.SizeGB, UsedPercent: d.UsedPercent, InodesPercent: d.InodesPercent,
			DaysUntilFull: d.ForecastDaysUntilFull, MeasuredAt: d.Timestamp,
		})
	}
	for _, i := range h.Diagnostics {
		if i.Severity == models.DiagnosticInfo {
			continue
		}
		out.AgentIssues = append(out.AgentIssues, i.Collector+": "+i.Message)
	}
	return out, nil
}

// --- Containers -----------------------------------------------------------

type containersIn struct {
	HostID string `json:"host_id,omitempty" jsonschema:"only this machine"`
	Name   string `json:"name,omitempty" jsonschema:"part of the container or image name, case ignored"`
	State  string `json:"state,omitempty" jsonschema:"only this state: running, exited, paused, restarting, created or dead"`
	pageIn
}

// containerState leaves out the environment variables and labels, which can
// hold secrets.
type containerState struct {
	ID        string    `json:"id"`
	Host      string    `json:"host"`
	HostID    string    `json:"host_id"`
	Name      string    `json:"name"`
	Project   string    `json:"compose_project,omitempty"`
	Image     string    `json:"image"`
	Tag       string    `json:"tag,omitempty"`
	State     string    `json:"state"`
	Status    string    `json:"status,omitempty"`
	Ports     string    `json:"ports,omitempty"`
	UpdatedAt time.Time `json:"updated_at"`
}

type containersOut struct {
	Containers []containerState `json:"containers"`
	Total      int              `json:"total"`
	NextCursor string           `json:"next_cursor,omitempty"`
}

func (t *tools) registerContainers(s *mcp.Server) {
	add(s, "list_containers", "List containers",
		"Docker containers with their machine, image, state, status text (duration, health, exit code), published ports and compose project. "+
			"updated_at is the last report: on a machine that is offline the state may have changed.", t.containers)
}

func (t *tools) containers(ctx context.Context, in containersIn) (any, error) {
	if in.HostID != "" {
		if _, err := t.visibleHost(ctx, in.HostID); err != nil {
			return nil, err
		}
	}
	all, err := t.Containers.GetAllDockerContainers(ctx)
	if err != nil {
		return nil, err
	}
	name := strings.ToLower(in.Name)
	kept := []containerState{}
	for _, c := range t.scope.Containers(all) {
		if (in.HostID != "" && c.HostID != in.HostID) || (in.State != "" && c.State != in.State) ||
			!strings.Contains(strings.ToLower(c.Name+"\n"+c.Image), name) {
			continue
		}
		kept = append(kept, containerState{
			ID: c.ID, Host: c.Hostname, HostID: c.HostID, Name: c.Name, Project: c.Labels["com.docker.compose.project"],
			Image: c.Image, Tag: c.ImageTag, State: c.State, Status: c.Status, Ports: c.Ports, UpdatedAt: c.UpdatedAt,
		})
	}
	return paginate(kept, in.pageIn, func(c containerState) string { return c.ID }, func(page []containerState, next string) any {
		return containersOut{Containers: page, Total: len(kept), NextCursor: next}
	})
}

// --- Alerts ---------------------------------------------------------------

type alertsIn struct {
	Status string `json:"status,omitempty" jsonschema:"open (default) or all, resolved ones included"`
	HostID string `json:"host_id,omitempty" jsonschema:"only this machine"`
	pageIn
}

type alert struct {
	ID       int64  `json:"id"`
	Severity string `json:"severity"`
	Rule     string `json:"rule"`
	Metric   string `json:"metric"`
	// Value is the measure when the alert fired.
	Value     float64 `json:"value"`
	Host      string  `json:"host,omitempty"`
	HostID    string  `json:"host_id,omitempty"`
	Container string  `json:"container,omitempty"`
	// Target identifies what the alert is about when it is not a machine.
	Target         string     `json:"target,omitempty"`
	TargetName     string     `json:"target_name,omitempty"`
	TriggeredAt    time.Time  `json:"triggered_at"`
	ResolvedAt     *time.Time `json:"resolved_at"`
	AcknowledgedAt *time.Time `json:"acknowledged_at,omitempty"`
	CausedBy       *int64     `json:"caused_by,omitempty"`
}

type alertsOut struct {
	Alerts     []alert `json:"alerts"`
	NextCursor string  `json:"next_cursor,omitempty"`
}

func (t *tools) registerAlerts(s *mcp.Server) {
	add(s, "list_alerts", "List alerts",
		"Alerts, newest first, open ones by default. severity is warn or crit; value is the measure when the alert fired, not the current one. "+
			"caused_by is the id of the alert for the machine being down that explains this one. "+
			"target names what is not a machine: ups:<id>, synthetic:…, proxmox:… or docker:…; target_name is the name of a Proxmox object or of a UPS, absent when it no longer exists.", t.alerts)
}

func (t *tools) alerts(ctx context.Context, in alertsIn) (any, error) {
	if err := oneOf("status", in.Status, "open", "all"); err != nil {
		return nil, err
	}
	before, err := numericCursor(in.Cursor)
	if err != nil {
		return nil, err
	}
	if in.HostID != "" {
		if _, err := t.visibleHost(ctx, in.HostID); err != nil {
			return nil, err
		}
	}
	return fit(in.Limit, func(limit int) (any, error) {
		found, err := t.Alerts.SearchAlertIncidents(ctx, database.AlertIncidentFilter{
			HostIDs: t.scope.IDs(), HostID: in.HostID, OpenOnly: in.Status != "all", BeforeID: before, Limit: limit + 1,
		})
		if err != nil {
			return nil, err
		}
		out := alertsOut{Alerts: []alert{}}
		if len(found) > limit {
			found = found[:limit]
			out.NextCursor = strconv.FormatInt(found[limit-1].ID, 10)
		}
		for _, i := range found {
			a := alert{
				ID: i.ID, Severity: i.Severity, Rule: i.RuleName, Metric: i.Metric, Value: i.Value, Host: i.OwnerName, HostID: i.OwnerID,
				Container: i.Container, TriggeredAt: i.TriggeredAt, ResolvedAt: i.ResolvedAt, AcknowledgedAt: i.AcknowledgedAt, CausedBy: i.CorrelatedWith,
			}
			if i.HostID != i.OwnerID {
				a.Target, a.TargetName = i.HostID, i.TargetName
			}
			out.Alerts = append(out.Alerts, a)
		}
		return out, nil
	})
}

// --- UPS ------------------------------------------------------------------

type upsIn struct{ pageIn }

type upsEventsIn struct {
	UPSID string `json:"ups_id" jsonschema:"id given by list_ups"`
	pageIn
}

type upsState struct {
	ID              string            `json:"id"`
	Name            string            `json:"name"`
	Description     string            `json:"description,omitempty"`
	Model           string            `json:"model,omitempty"`
	State           string            `json:"state"`
	Alarm           string            `json:"alarm,omitempty"`
	Measures        models.UPSMetrics `json:"measures"`
	OnBatterySince  *time.Time        `json:"on_battery_since,omitempty"`
	ReplaceBattery  *time.Time        `json:"replace_battery_since,omitempty"`
	MeasuresDatedAt *time.Time        `json:"measures_dated_at,omitempty"`
	Hosts           []string          `json:"hosts_fed"`
}

type upsOut struct {
	UPS        []upsState `json:"ups"`
	Total      int        `json:"total"`
	NextCursor string     `json:"next_cursor,omitempty"`
}

type upsEvent struct {
	Type          string    `json:"type"`
	OccurredAt    time.Time `json:"occurred_at"`
	DurationSec   *int64    `json:"duration_sec,omitempty"`
	BatteryCharge *float64  `json:"battery_charge"`
	RuntimeSec    *float64  `json:"runtime_sec"`
	Detail        string    `json:"detail,omitempty"`
}

type upsEventsOut struct {
	Events     []upsEvent `json:"events"`
	NextCursor string     `json:"next_cursor,omitempty"`
}

func (t *tools) registerUPS(s *mcp.Server) {
	add(s, "list_ups", "List UPS",
		"Uninterruptible power supplies: state (online, on_battery, low_battery, bypass, off, unreachable, paused, unknown), battery charge in percent, runtime in seconds, load, and the machines they feed. "+
			"measures_dated_at is present when the measures are not current: it is the date of the last good reading.", t.listUPS)
	add(s, "list_ups_events", "UPS history",
		"History of one UPS, newest first: power losses and returns with their duration, low battery, battery to replace, lost contact.", t.upsEvents)
}

func (t *tools) listUPS(ctx context.Context, in upsIn) (any, error) {
	list, err := t.UPS.List(ctx, t.scope)
	if err != nil {
		return nil, err
	}
	out := make([]upsState, len(list))
	for i, u := range list {
		out[i] = upsState{
			ID: u.ID, Name: u.Name, Description: u.Description, Model: strings.TrimSpace(u.Manufacturer + " " + u.Model), State: u.State, Alarm: u.Alarm,
			Measures: u.Metrics, OnBatterySince: u.OnBatterySince, ReplaceBattery: u.ReplaceBatterySince, MeasuresDatedAt: u.LastOKAt, Hosts: []string{},
		}
		for _, h := range u.Hosts {
			out[i].Hosts = append(out[i].Hosts, h.Name)
		}
	}
	return paginate(out, in.pageIn, func(u upsState) string { return u.ID }, func(page []upsState, next string) any {
		return upsOut{UPS: page, Total: len(out), NextCursor: next}
	})
}

func (t *tools) upsEvents(ctx context.Context, in upsEventsIn) (any, error) {
	before, err := numericCursor(in.Cursor)
	if err != nil {
		return nil, err
	}
	return fit(in.Limit, func(limit int) (any, error) {
		limit = min(limit, maxUPSEvents)
		events, err := t.UPS.Events(ctx, in.UPSID, before, limit)
		if err != nil {
			return nil, err
		}
		out := upsEventsOut{Events: make([]upsEvent, len(events))}
		if len(events) == limit {
			out.NextCursor = strconv.FormatInt(events[limit-1].ID, 10)
		}
		for i, e := range events {
			out.Events[i] = upsEvent{
				Type: e.Type, OccurredAt: e.OccurredAt, DurationSec: e.DurationSec, BatteryCharge: e.BatteryCharge, RuntimeSec: e.RuntimeSec, Detail: e.Detail,
			}
		}
		return out, nil
	})
}

// --- Monitoring -----------------------------------------------------------

type probesIn struct {
	Status string `json:"status,omitempty" jsonschema:"only checks in this state: up, down or unknown"`
	pageIn
}

type probe struct {
	ID        string     `json:"id"`
	Name      string     `json:"name"`
	Type      string     `json:"type"`
	Target    string     `json:"target"`
	Enabled   bool       `json:"enabled"`
	Status    string     `json:"status"`
	LatencyMs *int       `json:"latency_ms"`
	HTTPCode  *int       `json:"http_code,omitempty"`
	Error     string     `json:"error,omitempty"`
	Failures  int        `json:"consecutive_failures"`
	CheckedAt *time.Time `json:"checked_at"`
}

type probesOut struct {
	Probes     []probe `json:"probes"`
	Total      int     `json:"total"`
	NextCursor string  `json:"next_cursor,omitempty"`
}

type certsIn struct {
	ExpiresWithin int `json:"expires_within_days,omitempty" jsonschema:"only certificates still checked that end within this number of days, already expired ones included"`
	pageIn
}

type certificate struct {
	ID            string     `json:"id"`
	Name          string     `json:"name"`
	Host          string     `json:"host"`
	Port          int        `json:"port"`
	Enabled       bool       `json:"enabled"`
	ValidTo       *time.Time `json:"valid_to"`
	DaysRemaining *int       `json:"days_remaining"`
	Issuer        string     `json:"issuer,omitempty"`
	Error         string     `json:"error,omitempty"`
	CheckedAt     *time.Time `json:"checked_at"`
}

type certsOut struct {
	Certificates []certificate `json:"certificates"`
	Total        int           `json:"total"`
	NextCursor   string        `json:"next_cursor,omitempty"`
}

func (t *tools) registerMonitoring(s *mcp.Server) {
	add(s, "list_probes", "List availability checks",
		"Checks run by the server on websites, ports and addresses, with the result of the last one. A check with enabled false is no longer run: its status is old.", t.probes)
	add(s, "list_certificates", "List certificates",
		"Monitored TLS certificates with their end date. One with enabled false is no longer checked: its dates are those of the last check and it may have been renewed since. A certificate that could not be read has an error, and possibly the dates of the previous reading.", t.certificates)
}

func (t *tools) probes(ctx context.Context, in probesIn) (any, error) {
	if err := oneOf("status", in.Status, "up", "down", "unknown"); err != nil {
		return nil, err
	}
	list, err := t.Probes.ListProbes(ctx)
	if err != nil {
		return nil, err
	}
	kept := []probe{}
	for _, p := range list {
		if in.Status != "" && p.LastStatus != in.Status {
			continue
		}
		kept = append(kept, probe{
			ID: p.ID, Name: p.Name, Type: p.Type, Target: withoutSecrets(p.Target), Enabled: p.Enabled, Status: p.LastStatus, LatencyMs: p.LastLatencyMs,
			HTTPCode: p.LastStatusCode, Error: withoutSecrets(p.LastError), Failures: p.ConsecutiveFailures, CheckedAt: p.LastCheckedAt,
		})
	}
	return paginate(kept, in.pageIn, func(p probe) string { return p.ID }, func(page []probe, next string) any {
		return probesOut{Probes: page, Total: len(kept), NextCursor: next}
	})
}

func (t *tools) certificates(ctx context.Context, in certsIn) (any, error) {
	list, err := t.Certs.ListCerts(ctx)
	if err != nil {
		return nil, err
	}
	kept := []certificate{}
	for _, c := range list {
		if in.ExpiresWithin > 0 && (!c.Enabled || c.DaysRemaining == nil || *c.DaysRemaining > in.ExpiresWithin) {
			continue
		}
		kept = append(kept, certificate{
			ID: c.ID, Name: c.Name, Host: c.Host, Port: c.Port, Enabled: c.Enabled, ValidTo: c.ValidTo, DaysRemaining: c.DaysRemaining,
			Issuer: c.Issuer, Error: c.LastError, CheckedAt: c.LastCheckedAt,
		})
	}
	return paginate(kept, in.pageIn, func(c certificate) string { return c.ID }, func(page []certificate, next string) any {
		return certsOut{Certificates: page, Total: len(kept), NextCursor: next}
	})
}

// --- Helpers --------------------------------------------------------------

func oneOf(name, value string, accepted ...string) error {
	if value == "" || slices.Contains(accepted, value) {
		return nil
	}
	return apperr.Validation(name + " must be one of " + strings.Join(accepted, ", "))
}

func numericCursor(s string) (int64, error) {
	if s == "" {
		return 0, nil
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n <= 0 {
		return 0, apperr.Validation("invalid cursor")
	}
	return n, nil
}

var webAddress = regexp.MustCompile(`(?i)https?://[^\s"'<>]+`)

// withoutSecrets removes the user, password and query of the web addresses in a
// text: a checked address may carry a token.
func withoutSecrets(text string) string {
	return webAddress.ReplaceAllStringFunc(text, func(raw string) string {
		u, err := url.Parse(raw)
		if err != nil {
			return "[address]"
		}
		u.User, u.RawQuery, u.Fragment, u.RawFragment = nil, "", "", ""
		return u.String()
	})
}
