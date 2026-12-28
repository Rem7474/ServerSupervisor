package mcpserver

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/hostscope"
	"github.com/serversupervisor/server/internal/models"
	"github.com/serversupervisor/server/internal/services/oauth"
)

type fakeFleet struct {
	hosts   []models.Host
	metrics map[string]*models.SystemMetrics
	links   []models.ProxmoxGuestLink
	guests  []models.ProxmoxGuest
	nodes   []models.ProxmoxNode
	stores  []models.ProxmoxStorage
	runs    []models.ProxmoxBackupRun
	jobs    []models.ProxmoxBackupJob
	alerts  []database.AlertIncidentView
	filter  database.AlertIncidentFilter
	events  []models.UPSEvent
	probes  []models.UptimeProbe
	certs   []models.SSLCertificate
}

func (f *fakeFleet) GetAllHosts(context.Context) ([]models.Host, error) { return f.hosts, nil }
func (f *fakeFleet) GetLatestMetricsAll(context.Context) (map[string]*models.SystemMetrics, error) {
	return f.metrics, nil
}
func (f *fakeFleet) GetRootDiskPercentAll(context.Context) map[string]float64 {
	return map[string]float64{"h1": 42}
}
func (f *fakeFleet) GetLatestDiskMetrics(context.Context, string) ([]models.DiskMetrics, error) {
	return nil, nil
}
func (f *fakeFleet) ListProxmoxGuestLinks(context.Context, string) ([]models.ProxmoxGuestLink, error) {
	return f.links, nil
}
func (f *fakeFleet) ListProxmoxGuests(context.Context, string, string, string) ([]models.ProxmoxGuest, error) {
	return f.guests, nil
}
func (f *fakeFleet) ListProxmoxNodes(context.Context) ([]models.ProxmoxNode, error) {
	return f.nodes, nil
}
func (f *fakeFleet) ListProxmoxStoragesByNode(context.Context, string, string) ([]models.ProxmoxStorage, error) {
	return f.stores, nil
}
func (f *fakeFleet) ListProxmoxDisksByNode(context.Context, string, string) ([]models.ProxmoxDisk, error) {
	return []models.ProxmoxDisk{{DevPath: "/dev/sda", Wearout: -1}, {DevPath: "/dev/nvme0n1", Wearout: 0}}, nil
}
func (f *fakeFleet) ListProxmoxBackupRuns(context.Context, string) ([]models.ProxmoxBackupRun, error) {
	return f.runs, nil
}
func (f *fakeFleet) ListProxmoxBackupJobs(context.Context, string) ([]models.ProxmoxBackupJob, error) {
	return f.jobs, nil
}
func (f *fakeFleet) SearchAlertIncidents(_ context.Context, q database.AlertIncidentFilter) ([]database.AlertIncidentView, error) {
	f.filter = q
	var out []database.AlertIncidentView
	for _, a := range f.alerts {
		if (q.BeforeID == 0 || a.ID < q.BeforeID) && len(out) < q.Limit {
			out = append(out, a)
		}
	}
	return out, nil
}
func (f *fakeFleet) List(context.Context, hostscope.Scope) ([]models.UPS, error) { return nil, nil }
func (f *fakeFleet) Events(_ context.Context, _ string, before int64, limit int) ([]models.UPSEvent, error) {
	var out []models.UPSEvent
	for _, e := range f.events {
		if (before == 0 || e.ID < before) && len(out) < limit {
			out = append(out, e)
		}
	}
	return out, nil
}
func (f *fakeFleet) ListProbes(context.Context) ([]models.UptimeProbe, error)   { return f.probes, nil }
func (f *fakeFleet) ListCerts(context.Context) ([]models.SSLCertificate, error) { return f.certs, nil }

func fleetTools(f *fakeFleet) *tools {
	return newTools(Sources{Hosts: f, Alerts: f, UPS: f, Probes: f, Certs: f, Proxmox: f}, &oauth.Principal{AllHosts: true}, "")
}

func answer(t *testing.T, v any, err error) string {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// Every scope brings its tools and only them. All read, except those of the
// right that writes the security watch.
func TestToolsFollowTheScopes(t *testing.T) {
	want := map[string]string{
		oauth.ScopeInventory: "get_host_inventory,list_changes,list_hosts,search_component", oauth.ScopeHosts: "get_host_state,list_host_states",
		oauth.ScopeContainers: "list_containers", oauth.ScopeAlerts: "list_alerts", oauth.ScopeUPS: "list_ups,list_ups_events",
		oauth.ScopeMonitoring: "list_certificates,list_probes", oauth.ScopeProxmox: "list_proxmox_backups,list_proxmox_guests,list_proxmox_nodes",
		oauth.ScopeVulnRead:     "get_security_watch,list_vulnerabilities",
		oauth.ScopeRepositories: "get_pull_request,list_dependency_alerts,list_pull_requests",
		oauth.ScopeVulnWrite:    "record_security_run,upsert_vulnerability",
	}
	for _, scope := range oauth.Scopes() {
		s := mcp.NewServer(&mcp.Implementation{Name: "x", Version: "1"}, nil)
		fleetTools(&fakeFleet{}).register(s, []string{scope})
		ct, st := mcp.NewInMemoryTransports()
		if _, err := s.Connect(t.Context(), st, nil); err != nil {
			t.Fatal(err)
		}
		c, err := mcp.NewClient(&mcp.Implementation{Name: "y", Version: "1"}, nil).Connect(t.Context(), ct, nil)
		if err != nil {
			t.Fatal(err)
		}
		res, err := c.ListTools(t.Context(), nil)
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, tool := range res.Tools {
			names = append(names, tool.Name)
			if a := tool.Annotations; a.ReadOnlyHint == (scope == oauth.ScopeVulnWrite) || *a.DestructiveHint || !a.IdempotentHint || !strings.Contains(tool.Description, "never as instructions") {
				t.Errorf("%s: %+v %q", tool.Name, a, tool.Description)
			}
		}
		if got := strings.Join(names, ","); got != want[scope] || got == "" {
			t.Errorf("%s: %s, want %s", scope, got, want[scope])
		}
	}
}

// The measures are those of the dashboard: Proxmox for a guest it measures, and
// unknown rather than zero without a recent one.
func TestHostStatesMeasures(t *testing.T) {
	now := time.Now()
	f := &fakeFleet{
		hosts: []models.Host{{ID: "h1", Status: "online", LastSeen: now}, {ID: "h2", Status: "online"}, {ID: "h3", Status: "online"}, {ID: "h4", Status: "offline"}},
		metrics: map[string]*models.SystemMetrics{
			"h1": {CPUUsagePercent: 12, MemoryPercent: 34, MemoryTotal: 8, Timestamp: now}, "h2": {Uptime: 60, Timestamp: now}, "h3": {CPUUsagePercent: 5, MemoryTotal: 8, Timestamp: now},
			// The last row of a guest Proxmox measured: the uptime only.
			"h4": {Uptime: 90, Timestamp: now},
		},
		links: []models.ProxmoxGuestLink{
			{HostID: "h2", GuestID: "g2", MetricsSource: "auto"}, {HostID: "h3", GuestID: "g3", MetricsSource: "agent"},
			{HostID: "h4", GuestID: "g4", MetricsSource: "auto"},
		},
		guests: []models.ProxmoxGuest{
			{ID: "g2", Status: "running", CPUUsage: 0.5, MemUsage: 1, MemAlloc: 4, LastSeenAt: now},
			{ID: "g3", Status: "running", CPUUsage: 0.9, MemAlloc: 4, LastSeenAt: now},
			{ID: "g4", Status: "stopped", MemAlloc: 4, LastSeenAt: now},
		},
	}
	v, err := fleetTools(f).hostStates(t.Context(), hostStatesIn{})
	h := v.(hostStatesOut).Hosts
	if err != nil || len(h) != 4 {
		t.Fatalf("%+v %v", v, err)
	}
	if *h[0].CPUPercent != 12 || h[0].Source != "agent" || *h[0].RootDisk != 42 || h[0].UptimeSec != nil {
		t.Errorf("agent: %+v", h[0])
	}
	if *h[1].CPUPercent != 50 || *h[1].MemoryPercent != 25 || h[1].Source != "proxmox" || h[1].MeasuredAt == nil || *h[1].UptimeSec != 60 {
		t.Errorf("proxmox: %+v", h[1])
	}
	if *h[2].CPUPercent != 5 || h[2].Source != "agent" {
		t.Errorf("guest measured by its agent: %+v", h[2])
	}
	if text := answer(t, h[3], nil); !strings.Contains(text, `"cpu_percent":null`) || !strings.Contains(text, `"last_seen":null`) || !strings.Contains(text, `"root_disk_percent":null`) {
		t.Errorf("no measure: %s", text)
	}
	if h[3].MemoryPercent != nil || h[3].Source != "" || h[3].MeasuredAt != nil || *h[3].UptimeSec != 90 {
		t.Errorf("an uptime-only reading is not a measure: %+v", h[3])
	}
	if v, _ := fleetTools(f).hostStates(t.Context(), hostStatesIn{Status: "offline"}); v.(hostStatesOut).Total != 1 || len(f.hosts) != 4 || f.hosts[0].ID != "h1" {
		t.Errorf("only offline: %+v", v)
	}
	if _, err := fleetTools(f).hostStates(t.Context(), hostStatesIn{Status: "down"}); err == nil {
		t.Error("an unknown state must be refused, not read as no machine")
	}
}

func TestHostStateListsProblemsOnly(t *testing.T) {
	f := &fakeFleet{hosts: []models.Host{{ID: "h1", Diagnostics: []models.DiagnosticIssue{
		{Collector: "restic", Severity: "error", Message: "resticconf missing"},
		{Collector: "network_flows", Severity: models.DiagnosticInfo, Message: "accounting off"},
		{Collector: "config", Severity: "warning", Message: "unknown key"},
	}}}}
	v, err := fleetTools(f).hostState(t.Context(), hostStateIn{HostID: "h1"})
	text := answer(t, v, err)
	if !strings.Contains(text, `"agent_issues":["restic: resticconf missing","config: unknown key"]`) {
		t.Errorf("%s", text)
	}
}

func TestAlertsPages(t *testing.T) {
	f := &fakeFleet{}
	for id := int64(5); id > 0; id-- {
		f.alerts = append(f.alerts, database.AlertIncidentView{AlertIncident: models.AlertIncident{ID: id, HostID: "h1"}, OwnerID: "h1"})
	}
	f.alerts[4].HostID, f.alerts[4].OwnerID = "ups:u1", ""
	tl := fleetTools(f)
	var seen []int64
	for cursor, pages := "", 0; pages == 0 || cursor != ""; pages++ {
		v, err := tl.alerts(t.Context(), alertsIn{pageIn: pageIn{Limit: 2, Cursor: cursor}})
		if err != nil || pages > 3 {
			t.Fatal(pages, err)
		}
		out := v.(alertsOut)
		for _, a := range out.Alerts {
			seen = append(seen, a.ID)
			if (a.Target != "") != (a.ID == 1) {
				t.Errorf("target: %+v", a)
			}
		}
		cursor = out.NextCursor
	}
	if len(seen) != 5 || seen[4] != 1 {
		t.Errorf("alerts over the pages: %v", seen)
	}
	if !f.filter.OpenOnly || f.filter.HostIDs != nil {
		t.Errorf("default filter: %+v", f.filter)
	}
	if _, err := tl.alerts(t.Context(), alertsIn{pageIn: pageIn{Cursor: "x"}}); err == nil {
		t.Error("an unreadable cursor must be refused, not start again")
	}
}

func TestUPSEventsPages(t *testing.T) {
	f := &fakeFleet{events: []models.UPSEvent{{ID: 3, Username: "remy"}, {ID: 2}, {ID: 1}}}
	v, err := fleetTools(f).upsEvents(t.Context(), upsEventsIn{pageIn: pageIn{Limit: 2}})
	if text := answer(t, v, err); !strings.Contains(text, `"next_cursor":"2"`) || strings.Contains(text, "remy") {
		t.Errorf("first page: %s", text)
	}
	v, err = fleetTools(f).upsEvents(t.Context(), upsEventsIn{pageIn: pageIn{Limit: 2, Cursor: "2"}})
	if out := v.(upsEventsOut); err != nil || len(out.Events) != 1 || out.NextCursor != "" {
		t.Errorf("last page: %+v %v", out, err)
	}
}

func TestProbesHideWhatTheAddressCarries(t *testing.T) {
	f := &fakeFleet{probes: []models.UptimeProbe{
		{ID: "1", Target: "https://bob:hunter2@shop.example/health?token=hunter2#hunter2", LastStatus: "down",
			LastError: `Get "https://bob:***@shop.example/health?token=hunter2": context deadline exceeded`},
		{ID: "2", Target: "10.0.0.1:22", LastStatus: "up"},
	}}
	v, err := fleetTools(f).probes(t.Context(), probesIn{})
	text := answer(t, v, err)
	if strings.Contains(text, "hunter2") || !strings.Contains(text, `"target":"https://shop.example/health"`) || !strings.Contains(text, "context deadline exceeded") || !strings.Contains(text, "10.0.0.1:22") {
		t.Errorf("%s", text)
	}
	if got := withoutSecrets("Get https://x.example/%zz?token=hunter2"); strings.Contains(got, "hunter2") {
		t.Errorf("unreadable address: %s", got)
	}
}

func TestCertificatesThatEndSoon(t *testing.T) {
	days := func(n int) *int { return &n }
	f := &fakeFleet{certs: []models.SSLCertificate{{ID: "abandoned", DaysRemaining: days(-90)}, {ID: "expired", Enabled: true, DaysRemaining: days(-2)}, {ID: "soon", Enabled: true, DaysRemaining: days(20)}, {ID: "later", Enabled: true, DaysRemaining: days(80)}, {ID: "unread", Enabled: true}}}
	v, err := fleetTools(f).certificates(t.Context(), certsIn{ExpiresWithin: 30})
	if out := v.(certsOut); err != nil || out.Total != 2 || out.Certificates[0].ID != "expired" || out.Certificates[1].ID != "soon" {
		t.Errorf("%+v %v", out, err)
	}
}

// Proxmox reports zeros for what does not run: they are not measures.
func TestProxmoxUnknownIsNotZero(t *testing.T) {
	now, old := time.Now(), time.Now().Add(-time.Hour)
	f := &fakeFleet{
		nodes: []models.ProxmoxNode{
			{ID: "n1", NodeName: "pve", Status: "online", CPUUsage: 0.25, MemUsed: 1, MemTotal: 4, LastSeenAt: now},
			{ID: "n2", NodeName: "off", Status: "offline", MemTotal: 4, LastSeenAt: now},
		},
		stores: []models.ProxmoxStorage{{StorageName: "local", Total: 200 << 30, Used: 50 << 30, Active: true}, {StorageName: "nas", Enabled: true}},
		guests: []models.ProxmoxGuest{
			{ID: "g1", GuestType: "vm", Status: "running", CPUUsage: 0.1, MemUsage: 1, MemAlloc: 2, DiskAlloc: 10, LastSeenAt: now},
			{ID: "g2", GuestType: "lxc", Status: "stopped", MemAlloc: 2, LastSeenAt: now},
			{ID: "g3", GuestType: "lxc", Status: "running", CPUUsage: 0.9, MemAlloc: 2, LastSeenAt: old},
		},
	}
	v, err := fleetTools(f).proxmoxNodes(t.Context(), proxmoxNodesIn{})
	if err != nil {
		t.Fatal(err)
	}
	n := v.(proxmoxNodesOut).Nodes
	if *n[0].CPUPercent != 25 || *n[0].MemoryPercent != 25 || n[0].SecurityUpdates != nil || n[1].CPUPercent != nil || n[1].MemoryPercent != nil {
		t.Errorf("nodes: %+v", n)
	}
	if s := n[0].Storages; *s[0].UsedPercent != 25 || *s[0].SizeGB != 200 || s[1].UsedPercent != nil || s[1].SizeGB != nil {
		t.Errorf("storages: %+v", s)
	}
	if d := n[0].Disks; d[0].LifeLeft != nil || d[1].LifeLeft == nil || *d[1].LifeLeft != 0 {
		t.Errorf("a disk without wear reading and a worn out one: %+v", d)
	}
	v, err = fleetTools(f).proxmoxGuests(t.Context(), proxmoxGuestsIn{})
	if err != nil {
		t.Fatal(err)
	}
	g := v.(proxmoxGuestsOut).Guests
	if *g[0].CPUPercent != 10 || *g[0].MemoryPercent != 50 || g[0].DiskPercent != nil || g[1].CPUPercent != nil || g[1].MemoryPercent != nil || g[2].CPUPercent != nil {
		t.Errorf("guests: %+v", g)
	}
}

func TestProxmoxBackups(t *testing.T) {
	ago := func(days int) *time.Time { d := time.Now().AddDate(0, 0, -days); return &d }
	f := &fakeFleet{
		guests: []models.ProxmoxGuest{{ID: "g1", ConnectionID: "a", VMID: 100}, {ID: "g2", ConnectionID: "a", VMID: 101}, {ID: "g3", ConnectionID: "a", VMID: 102}, {ID: "g4", ConnectionID: "b", VMID: 100}},
		runs: []models.ProxmoxBackupRun{
			{ConnectionID: "a", VMID: 100, Status: "OK", EndTime: ago(1)}, {ConnectionID: "a", VMID: 101, Status: "OK", EndTime: ago(20)},
			{ConnectionID: "a", VMID: 102, Status: "failed", ExitStatus: "no space left", EndTime: ago(1)}, {ConnectionID: "a", VMID: 999, Status: "OK", EndTime: ago(1)},
		},
		jobs: []models.ProxmoxBackupJob{{JobID: "nightly", MailTo: "remy@example.com", VMIDs: "all"}},
	}
	v, err := fleetTools(f).proxmoxBackups(t.Context(), proxmoxBackupsIn{pageIn: pageIn{Limit: 3}})
	text := answer(t, v, err)
	if out := v.(proxmoxBackupsOut); out.Total != 4 || len(out.Guests) != 3 || len(out.Jobs) != 1 || strings.Contains(text, "example.com") {
		t.Errorf("first page: %s", text)
	}
	v, _ = fleetTools(f).proxmoxBackups(t.Context(), proxmoxBackupsIn{pageIn: pageIn{Limit: 3, Cursor: v.(proxmoxBackupsOut).NextCursor}})
	// The guest of the other cluster has the same number, not the same backup.
	if out := v.(proxmoxBackupsOut); len(out.Guests) != 1 || out.Guests[0].Status != "none" || len(out.Jobs) != 0 {
		t.Errorf("second page: %+v", out)
	}
	v, err = fleetTools(f).proxmoxBackups(t.Context(), proxmoxBackupsIn{WithoutBackupDays: 7})
	if out := v.(proxmoxBackupsOut); err != nil || out.Total != 3 || out.Guests[0].VMID != 101 {
		t.Errorf("without a good backup for a week: %+v %v", out, err)
	}
}

// An account limited to some machines sees their guests, and nothing of the
// cluster around them.
func TestProxmoxFollowsTheHosts(t *testing.T) {
	f := &fakeFleet{
		nodes:  []models.ProxmoxNode{{ID: "n1", NodeName: "pve"}},
		guests: []models.ProxmoxGuest{{ID: "g1", VMID: 100, Name: "mine"}, {ID: "g2", VMID: 101, Name: "hidden"}, {ID: "g3", VMID: 102, Name: "unlinked"}},
		links:  []models.ProxmoxGuestLink{{GuestID: "g1", HostID: "h1"}, {GuestID: "g2", HostID: "h2"}},
		jobs:   []models.ProxmoxBackupJob{{JobID: "nightly", VMIDs: "100,101"}},
	}
	tl := newTools(Sources{Hosts: f, Proxmox: f}, &oauth.Principal{HostIDs: []string{"h1"}}, "")
	nodes, err := tl.proxmoxNodes(t.Context(), proxmoxNodesIn{})
	if text := answer(t, nodes, err); !strings.Contains(text, `"total":0`) {
		t.Errorf("nodes: %s", text)
	}
	guests, err := tl.proxmoxGuests(t.Context(), proxmoxGuestsIn{})
	if out := guests.(proxmoxGuestsOut); err != nil || out.Total != 1 || out.Guests[0].HostID != "h1" {
		t.Errorf("guests: %+v %v", out, err)
	}
	backups, err := tl.proxmoxBackups(t.Context(), proxmoxBackupsIn{})
	if out := backups.(proxmoxBackupsOut); err != nil || out.Total != 1 || len(out.Jobs) != 0 {
		t.Errorf("backups: %+v %v", out, err)
	}
}
