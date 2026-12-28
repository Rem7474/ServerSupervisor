package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/gorilla/websocket"

	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/dispatch"
	"github.com/serversupervisor/server/internal/events"
	"github.com/serversupervisor/server/internal/models"
	"github.com/serversupervisor/server/internal/scheduler"
	"github.com/serversupervisor/server/internal/testutil"
	"github.com/serversupervisor/server/internal/ws"
)

// Every object of a host carries the host id in its texts, so finding this id
// in an answer means that the answer says something about the host.
const (
	shownHost  = "zz-shown"
	hiddenHost = "zz-hidden"
)

// aggregateReads answer with numbers or flags computed over the visible hosts:
// the two accounts must read different ones.
var aggregateReads = []string{"/metrics/summary", "/apt/summary", "/exposure/summary", "/dashboard/attention", "/logs/hits", "/features"}

// readsWithoutHostData are the reads open to a limited account that say nothing
// about a supervised host, and why. TestHostScopeReads fails on a read that
// neither shows the hidden host to an unlimited account nor is listed here: a
// new one has to be seeded, or classified on purpose.
var readsWithoutHostData = map[string]string{
	"/proxmox/nodes/metrics":             "the Proxmox cluster, not a supervised host",
	"/proxmox/nodes/:id/services":        "the Proxmox cluster, not a supervised host",
	"/proxmox/nodes/:id/status":          "the Proxmox cluster, not a supervised host",
	"/proxmox/nodes/:id/syslog":          "the Proxmox cluster, not a supervised host",
	"/proxmox/nodes/:id/tasks":           "the Proxmox cluster, not a supervised host",
	"/proxmox/nodes/:id/tasks/:upid/log": "the Proxmox cluster, not a supervised host",
	"/proxmox/nodes/:id/guest-networks":  "the Proxmox cluster, not a supervised host",
	"/proxmox/nodes/:id/guest-exposure":  "the Proxmox cluster, not a supervised host",
	"/proxmox/nodes/:id/disks":           "the Proxmox cluster, not a supervised host",
	"/proxmox/nodes/:id/rrd":             "the Proxmox cluster, not a supervised host",
	"/proxmox/firewall":                  "the Proxmox cluster, not a supervised host",
	"/proxmox/firewall/scope":            "the Proxmox cluster, not a supervised host",
	"/proxmox/firewall/changes":          "the Proxmox cluster, not a supervised host",
	"/proxmox/firewall/evaluate":         "the Proxmox cluster, not a supervised host",
	"/proxmox/firewall/macros":           "the Proxmox cluster, not a supervised host",
	"/proxmox/guests":                    "the Proxmox cluster, not a supervised host",
	"/proxmox/guests/:id/metrics":        "the Proxmox cluster, not a supervised host",
	"/proxmox/guests/:id/exposure":       "the Proxmox cluster, not a supervised host",
	"/proxmox/backup-jobs":               "the Proxmox cluster, not a supervised host",
	"/proxmox/backup-runs":               "the Proxmox cluster, not a supervised host",
	"/proxmox/summary":                   "the Proxmox cluster, not a supervised host",
	"/proxmox/tasks":                     "the Proxmox cluster, not a supervised host",
	"/ups/:id/events":                    "the UPS itself: power cuts and battery, not a supervised host",
	"/ups/:id/history":                   "the UPS itself: power cuts and battery, not a supervised host",
	"/push/vapid-public-key":             "the same for everyone",
	"/openapi.json":                      "the same for everyone",
	"/alert-rule-templates":              "the same for everyone",
	"/registry-credentials":              "the same for everyone",
	"/auth/login-events":                 "the account itself",
	"/auth/profile":                      "the account itself",
	"/auth/mfa/status":                   "the account itself",
	"/auth/webauthn/credentials":         "the account itself",
	"/auth/api-keys":                     "the account itself",
	"/auth/host-permissions":             "the account itself",
	"/audit/logs/me":                     "the account itself",
	"/oauth/grants":                      "the account itself",
	"/ssl/certificates":                  "what is watched from outside: addresses and certificates, not hosts",
	"/ssl/certificates/:id":              "what is watched from outside: addresses and certificates, not hosts",
	"/ssl/certificates/:id/history":      "what is watched from outside: addresses and certificates, not hosts",
	"/uptime/probes":                     "what is watched from outside: addresses and certificates, not hosts",
	"/uptime/probes/:id":                 "what is watched from outside: addresses and certificates, not hosts",
	"/uptime/probes/:id/history":         "what is watched from outside: addresses and certificates, not hosts",
	"/uptime/probes/:id/history/buckets": "what is watched from outside: addresses and certificates, not hosts",
	"/uptime/probes/:id/stats":           "what is watched from outside: addresses and certificates, not hosts",
	"/uptime/board":                      "what is watched from outside: addresses and certificates, not hosts",
	"/uptime/sla":                        "what is watched from outside: addresses and certificates, not hosts",
	"/network/policy":                    "the network policy: zones and rules of the whole network",
	"/network/policy/seed":               "the network policy: zones and rules of the whole network",
	"/network/policy/npm":                "the network policy: zones and rules of the whole network",
	"/network/policy/compliance":         "the network policy: zones and rules of the whole network",
	"/npm/connections":                   "the reverse proxy: published domains and their target",
	"/npm/connections/:id/proxy-hosts":   "the reverse proxy: published domains and their target",
	"/npm/proxy-hosts":                   "the reverse proxy: published domains and their target",
}

type hostObjects struct{ task, command, tracker, webhook, backupRun, link, guest, node, ups string }

func seedHostData(t *testing.T, db *database.DB, i int, host, connID string) hostObjects {
	t.Helper()
	ctx := context.Background()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	var o hostObjects
	named := func(what string) string { return what + "-" + host }

	must(db.RegisterHost(ctx, &models.Host{ID: host, Name: named("name"), Hostname: named("hostname"), IPAddress: fmt.Sprintf("10.0.0.%d", i), APIKey: host, Status: "offline"}))
	_, err := db.InsertMetrics(ctx, &models.SystemMetrics{HostID: host, Timestamp: time.Now().Add(-time.Minute), CPUUsagePercent: float64(10 * i), MemoryPercent: float64(10 * i), Hostname: named("hostname")})
	must(err)
	must(db.UpsertDockerContainers(ctx, host, []models.DockerContainer{{
		ID: named("cid"), HostID: host, ContainerID: named("cid"), Name: named("container"), Image: named("image"), ImageTag: "1", State: "running",
		Labels: map[string]string{"com.docker.compose.project": named("project"), "com.docker.compose.service": "web"},
	}, {
		ID: named("cid2"), HostID: host, ContainerID: named("cid2"), Name: named("untracked"), Image: named("other"), ImageTag: "1", State: "running",
		Labels: map[string]string{"com.docker.compose.project": named("project"), "com.docker.compose.service": "db"},
	}}))
	must(db.UpsertComposeProjects(ctx, host, []models.ComposeProject{{ID: named("project"), HostID: host, Name: named("project"), Services: []string{"web"}}}))
	must(db.UpsertAptStatus(ctx, &models.AptStatus{HostID: host, PendingPackages: i, PackageList: `["` + named("package") + `"]`, CVEList: `[{"id":"CVE-1","severity":"HIGH"}]`}))
	must(db.UpsertUUStatus(ctx, host, models.UnattendedUpgradesStatus{Installed: true}))
	task, err := db.CreateScheduledTask(ctx, models.ScheduledTask{HostID: host, Name: named("task"), Module: "apt", Action: "update", Payload: "{}", CronExpression: "0 3 * * *"})
	must(err)
	o.task = task.ID
	cmd, err := db.CreateRemoteCommand(ctx, host, "apt", "update", named("target"), "{}", "someone", nil)
	must(err)
	o.command = cmd.ID
	must(db.LinkCommandToScheduledTask(ctx, cmd.ID, task.ID))
	must(db.UpdateRemoteCommandStatus(ctx, cmd.ID, "completed", named("output")))
	_, err = db.CreateAuditLog(ctx, "someone", "apt_update", host, "192.0.2.1", named("details"), "success")
	must(err)
	_, err = db.CreateMaintenanceWindow(ctx, models.MaintenanceWindow{HostID: &host, Reason: named("reason"), StartsAt: time.Now(), EndsAt: time.Now().Add(time.Hour)})
	must(err)
	_, err = db.SyncExposureFindings(ctx, host, []database.ExposureFindingInput{{RuleKey: "docker_api_tcp", Subject: named("subject"), Severity: "high", Evidence: map[string]any{}}})
	must(err)
	run, err := db.CreateBackupRun(ctx, models.BackupRun{HostID: host, Profile: named("profile"), TriggeredBy: "someone", Status: "completed", StartedAt: time.Now()})
	must(err)
	o.backupRun = run.ID
	tracker, err := db.CreateReleaseTracker(ctx, models.ReleaseTracker{Name: named("tracker"), TrackerType: "docker", DockerImage: named("image"), DockerTag: "1", HostID: host, Enabled: true})
	must(err)
	o.tracker = tracker.ID
	_, err = db.CreateReleaseTrackerExecution(ctx, models.ReleaseTrackerExecution{TrackerID: tracker.ID, TagName: named("tag"), Status: "completed"})
	must(err)
	exec := func(query string, args ...any) {
		t.Helper()
		_, err := db.Exec(ctx, query, args...)
		must(err)
	}
	exec(`INSERT INTO release_tracker_tag_digests (tracker_id, tag, digest) VALUES ($1, $2, 'sha256:1')`, tracker.ID, named("tag"))
	exec(`INSERT INTO inventory_targets (id, kind, name, host_id) VALUES ($1, 'host', $1, $1) ON CONFLICT DO NOTHING`, host)
	exec(`INSERT INTO inventory_sections (target_id, name, status, collected_at, received_at, last_ok_at) VALUES ($1, 'packages', 'ok', now(), now(), now())`, host)
	exec(`INSERT INTO inventory_components (target_id, section, kind, name, version, first_seen_at, changed_at) VALUES ($1, 'packages', 'package', $2, '1', now(), now())`, host, named("package"))
	exec(`INSERT INTO inventory_changes (target_id, change, kind, name, detected_at) VALUES ($1, 'added', 'package', $2, now())`, host, named("package"))
	hook, err := db.CreateGitWebhook(ctx, models.GitWebhook{Name: named("webhook"), Secret: "s", Provider: "github", HostID: host, CustomTaskID: "deploy", Enabled: true})
	must(err)
	o.webhook = hook.ID
	_, err = db.CreateWebhookExecution(ctx, models.GitWebhookExecution{WebhookID: hook.ID, Provider: "github", RepoName: named("repo"), Status: "completed"})
	must(err)

	name, warn := named("rule"), 1.0
	rule := models.AlertRule{Name: &name, SourceType: "agent", HostID: &host, TargetType: "host", Metric: "cpu", Operator: ">", ThresholdWarn: &warn, Enabled: true}
	rule.Actions.Channels = []string{"browser"}
	must(db.CreateAlertRule(ctx, &rule))
	_, err = db.CreateAlertIncident(ctx, rule.ID, host, 2, "warn")
	must(err)

	must(db.UpsertProxmoxNode(ctx, connID, fmt.Sprintf("pve%d", i), "online", 4, 0.1, 1, 1, 1, "8", "", ""))
	must(db.UpsertProxmoxGuest(ctx, connID, fmt.Sprintf("pve%d", i), "vm", 100+i, fmt.Sprintf("vm%d", i), "running", 1, 0, 1, 1, 1, 1, 1, ""))
	guests, err := db.ListProxmoxGuests(ctx, "", "", "")
	must(err)
	for _, g := range guests {
		if g.VMID == 100+i {
			o.guest = g.ID
		}
	}
	link, err := db.UpsertProxmoxGuestLink(ctx, o.guest, host, "confirmed", "auto")
	must(err)
	o.link = link.ID
	nodes, err := db.ListProxmoxNodes(ctx)
	must(err)
	for _, n := range nodes {
		if n.NodeName == fmt.Sprintf("pve%d", i) {
			o.node = n.ID
			must(db.SetProxmoxNodeSensorSource(ctx, n.ID, host))
		}
	}
	upsConn, err := db.CreateUPSConnection(ctx, models.UPSConnectionRequest{Name: fmt.Sprintf("nut%d", i), Host: "192.0.2.20", Port: 3492 + i, Enabled: true, PollIntervalSec: 10})
	must(err)
	o.ups, err = db.CreateUPS(ctx, upsConn, fmt.Sprintf("ups%d", i), "")
	must(err)
	must(db.SetUPSHosts(ctx, o.ups, []string{host}))
	return o
}

// fakeLogStore answers like VictoriaLogs holding one line per host: a query
// that names no host reads both.
func fakeLogStore(t *testing.T) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query, count := r.FormValue("query"), 0
		for _, host := range []string{shownHost, hiddenHost} {
			if strings.Contains(query, "host_id") && !strings.Contains(query, host) {
				continue
			}
			count++
			if strings.HasSuffix(r.URL.Path, "/query") {
				_, _ = fmt.Fprintf(w, "{\"_time\":\"2026-01-01T00:00:00Z\",\"_msg\":\"line\",\"host_id\":%q}\n", host)
			}
		}
		if strings.HasSuffix(r.URL.Path, "/hits") {
			_, _ = fmt.Fprintf(w, `{"hits":[{"timestamps":["2026-01-01T00:00:00Z"],"values":[%d]}]}`, count)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

// TestHostScopeReads calls every read and every live channel as two operators,
// one of which is limited to a host, and requires that the limited one learns
// nothing about the other host.
func TestHostScopeReads(t *testing.T) {
	db, cfg := testutil.NewPostgresDBWithConfig(t)
	cfg.RateLimitRPS, cfg.RateLimitBurst = 100000, 100000
	cfg.LogsEnabled, cfg.VictoriaLogsURL = true, fakeLogStore(t).URL
	ctx := context.Background()
	disp := dispatch.New(db)
	r, _, _, _, _, _, cleanup := SetupRouter(db, cfg, ws.NewNotificationHub(), events.NewBus(), scheduler.New(db, disp), disp)
	t.Cleanup(cleanup)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}

	connID, err := db.CreateProxmoxConnection(ctx, models.ProxmoxConnectionRequest{Name: "pve", APIURL: "https://192.0.2.10:8006", TokenID: "t", TokenSecret: "s"})
	must(err)
	objects := map[string]hostObjects{
		shownHost:  seedHostData(t, db, 1, shownHost, connID),
		hiddenHost: seedHostData(t, db, 2, hiddenHost, connID),
	}
	// Only the hidden host reads web logs: /features must not say so to the limited account.
	must(db.InsertWebLogSnapshot(ctx, hiddenHost, &models.WebLogReport{Source: "nginx"}))
	must(db.SaveNetworkTopologyConfig(ctx, &models.NetworkTopologyConfig{
		RootHostID: hiddenHost, RootLabel: "proxy " + hiddenHost, ServiceMap: "{}",
		HostOverrides:  fmt.Sprintf(`[{"hostId":%q},{"hostId":%q}]`, shownHost, hiddenHost),
		ManualServices: fmt.Sprintf(`[{"hostId":%q},{"hostId":%q}]`, shownHost, hiddenHost),
		NodePositions:  fmt.Sprintf(`{"root":{},"host-%s":{},"host-%s":{}}`, shownHost, hiddenHost),
	}))

	token := func(name string) string {
		must(db.CreateUser(ctx, name, "x", models.RoleOperator))
		signed, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
			"sub": name, "role": models.RoleOperator, "exp": time.Now().Add(time.Hour).Unix(),
		}).SignedString([]byte(cfg.JWTSecret))
		must(err)
		return signed
	}
	free, limited := token("free"), token("limited")
	must(db.SetHostPermission(ctx, "limited", shownHost, models.RoleOperator))

	get := func(token, path string) (int, string) {
		reqCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		req := httptest.NewRequestWithContext(reqCtx, http.MethodGet, path, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w.Code, w.Body.String()
	}
	// target fills the parameters of a route with objects of a host. own is
	// false when the route has no parameter tied to a host.
	target := func(path, host string) (filled string, own bool) {
		o := objects[host]
		for prefix, id := range map[string]string{
			"/hosts/:id": host, "/audit/logs/host/:host_id": host, "/scheduled-tasks/:id": o.task, "/commands/:id": o.command,
			"/release-trackers/:id": o.tracker, "/webhooks/git/:id": o.webhook, "/backup/runs/:runId": o.backupRun,
			"/proxmox/links/:id": o.link, "/proxmox/nodes/:id": o.node, "/inventory/targets/:id": host, "/proxmox/guests/:id": o.guest, "/ups/:id": o.ups, "/ws/hosts/:id": host, "/ws/commands/stream/:command_id": o.command,
		} {
			if rest, ok := strings.CutPrefix(path, prefix); ok && (rest == "" || rest[0] == '/') {
				path, own = prefix[:strings.Index(prefix, ":")]+id+rest, true
				break
			}
		}
		segments := strings.Split(path, "/")
		for i, s := range segments {
			if strings.HasPrefix(s, ":") {
				segments[i] = "00000000-0000-0000-0000-000000000000"
			}
		}
		if path == "/inventory/search" {
			segments = append(segments[:len(segments)-1], "search?name=package")
		}
		return "/api/v1" + strings.Join(segments, "/"), own && !strings.HasPrefix(path, "/proxmox/nodes/") && !strings.HasPrefix(path, "/ups/") && !strings.HasSuffix(path, "/link")
	}

	listed := map[string]bool{}
	for _, ri := range r.Routes() {
		path, ok := strings.CutPrefix(ri.Path, "/api/v1")
		if !ok || ri.Method != http.MethodGet || strings.HasPrefix(path, "/ws/") {
			continue
		}
		if a := actionOf(t, ri.Method, ri.Path); a != nil && a.Role == models.RoleAdmin {
			continue // closed to every other account: TestAuthzMatchesRoutes
		}
		onShown, own := target(path, shownHost)
		onHidden, _ := target(path, hiddenHost)
		code, seen := get(limited, onHidden)
		if strings.Contains(seen, hiddenHost) {
			t.Errorf("GET %s shows the hidden host to a limited account (%d)", path, code)
		}
		if strings.HasPrefix(path, "/hosts/:id") {
			if code != http.StatusForbidden {
				t.Errorf("GET %s on the hidden host answers %d", path, code)
			}
			if code, _ := get(limited, onShown); code == http.StatusForbidden {
				t.Errorf("GET %s on the shown host is refused", path)
			}
			continue
		}
		_, all := get(free, onHidden)
		_, own1 := get(limited, onShown)
		switch {
		case slices.Contains(aggregateReads, path):
			if all == seen {
				t.Errorf("GET %s gives the same numbers to both accounts: %s", path, all)
			}
		case strings.Contains(all, hiddenHost):
			if !strings.Contains(own1, shownHost) {
				t.Errorf("GET %s hides the shown host too: %.200s", path, own1)
			}
			if own && !strings.Contains(seen, "not found") {
				t.Errorf("GET %s of the hidden host is not answered as unknown: %.200s", path, seen)
			}
		default:
			listed[path] = true
			if readsWithoutHostData[path] == "" {
				t.Errorf("GET %s: seed it with host data, or say in readsWithoutHostData why it has none: %.120s", path, all)
			}
		}
	}
	for path := range readsWithoutHostData {
		if !listed[path] {
			t.Errorf("%s does not belong in readsWithoutHostData", path)
		}
	}

	// One forbidden host refuses the whole request, before anything is sent.
	req := httptest.NewRequestWithContext(ctx, http.MethodPost, "/api/v1/apt/command", strings.NewReader(fmt.Sprintf(`{"host_ids":[%q,%q],"command":"update"}`, shownHost, hiddenHost)))
	req.Header.Set("Authorization", "Bearer "+limited)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	pending, err := db.ClaimPendingRemoteCommands(ctx, shownHost)
	must(err)
	if w.Code != http.StatusForbidden || !json.Valid(w.Body.Bytes()) || len(pending) != 0 {
		t.Errorf("apt command on a forbidden host: %d %s, %d sent", w.Code, w.Body.String(), len(pending))
	}

	srv := httptest.NewServer(r)
	defer srv.Close()
	first := func(token, path string) string {
		conn, resp, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http")+path, nil)
		if resp != nil {
			defer func() { _ = resp.Body.Close() }()
		}
		must(err)
		defer func() { _ = conn.Close() }()
		must(conn.WriteJSON(map[string]string{"type": "auth", "token": token}))
		must(conn.SetReadDeadline(time.Now().Add(5 * time.Second)))
		_, raw, err := conn.ReadMessage()
		if err != nil {
			return err.Error()
		}
		return string(raw)
	}
	adminOnly := []string{"/ws/notifications", "/ws/proxmox/console/:guest_id", "/ws/proxmox/vnc/:guest_id"}
	for _, ri := range r.Routes() {
		path := strings.TrimPrefix(ri.Path, "/api/v1")
		if !strings.HasPrefix(path, "/ws/") {
			continue
		}
		onShown, own := target(path, shownHost)
		onHidden, _ := target(path, hiddenHost)
		if slices.Contains(adminOnly, path) {
			if got := first(free, onShown); !strings.Contains(got, "forbidden") && !strings.Contains(got, "admin only") && !strings.Contains(got, "4403") {
				t.Errorf("%s is open to an operator: %.200s", path, got)
			}
			continue
		}
		if all := first(free, onHidden); !strings.Contains(all, hiddenHost) {
			t.Errorf("%s: nothing about the hidden host reaches an unlimited account: %.200s", path, all)
		}
		if got := first(limited, onShown); !strings.Contains(got, shownHost) {
			t.Errorf("%s hides the shown host: %.200s", path, got)
		}
		got := first(limited, onHidden)
		if strings.Contains(got, hiddenHost) {
			t.Errorf("%s shows the hidden host to a limited account", path)
		}
		if own {
			var msg struct{ Type string }
			if _ = json.Unmarshal([]byte(got), &msg); msg.Type != "auth_error" {
				t.Errorf("%s is open on the hidden host: %.200s", path, got)
			}
		}
	}
}
