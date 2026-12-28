package api

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/serversupervisor/server/internal/authz"
	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/dispatch"
	"github.com/serversupervisor/server/internal/events"
	"github.com/serversupervisor/server/internal/models"
	"github.com/serversupervisor/server/internal/scheduler"
	"github.com/serversupervisor/server/internal/testutil"
	"github.com/serversupervisor/server/internal/ws"
)

// actionOf returns the action of authz.Actions that opens a route, if any.
func actionOf(t *testing.T, method, path string) *authz.Action {
	t.Helper()
	route := method + " " + strings.TrimPrefix(path, "/api/v1")
	var found *authz.Action
	for i := range authz.Actions {
		for _, r := range authz.Actions[i].Routes {
			if prefix, ok := strings.CutSuffix(r, "*"); r == route || ok && strings.HasPrefix(route, prefix) {
				if found != nil && found != &authz.Actions[i] {
					t.Errorf("%s belongs to both %s and %s", route, found.Name, authz.Actions[i].Name)
				}
				found = &authz.Actions[i]
			}
		}
	}
	return found
}

// TestAuthzMatchesRoutes calls every /api/v1 route as non-admin accounts,
// limited to some hosts or not, and requires a 403 exactly where the list sent
// to the interface says the action is not granted.
func TestAuthzMatchesRoutes(t *testing.T) {
	db, cfg := testutil.NewPostgresDBWithConfig(t)
	cfg.RateLimitRPS, cfg.RateLimitBurst = 100000, 100000
	cfg.LogsEnabled = true
	cfg.MCPEnabled, cfg.OAuthTokenKey = true, strings.Repeat("k", 32)
	disp := dispatch.New(db)
	r, _, _, _, _, _, cleanup := SetupRouter(db, cfg, ws.NewNotificationHub(), events.NewBus(), scheduler.New(db, disp), disp)
	t.Cleanup(cleanup)
	ctx := context.Background()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}

	const operated, viewed, hidden = "host-operated", "host-viewed", "host-hidden"
	for i, id := range []string{operated, viewed, hidden} {
		must(db.RegisterHost(ctx, &models.Host{ID: id, Name: id, IPAddress: fmt.Sprintf("10.0.0.%d", i+1), APIKey: id}))
	}

	// An object of the host, for the routes that take its id instead.
	objectOf := func(path, host string) string {
		switch {
		case strings.HasPrefix(path, "/api/v1/scheduled-tasks/:id"):
			task, err := db.CreateScheduledTask(ctx, models.ScheduledTask{HostID: host, Name: "t", Module: "apt", Action: "update", Payload: "{}", CronExpression: "0 3 * * *"})
			must(err)
			return task.ID
		case strings.HasPrefix(path, "/api/v1/maintenance-windows/:id"):
			w, err := db.CreateMaintenanceWindow(ctx, models.MaintenanceWindow{HostID: &host, Reason: "t", StartsAt: time.Now(), EndsAt: time.Now().Add(time.Hour)})
			must(err)
			return w.ID
		case strings.HasPrefix(path, "/api/v1/exposure/findings/:id"):
			_, err := db.SyncExposureFindings(ctx, host, []database.ExposureFindingInput{{RuleKey: "docker_api_tcp", Subject: "tcp/2375", Severity: "high", Evidence: map[string]any{}}})
			must(err)
			found, err := db.ListExposureFindings(ctx, models.ExposureFindingFilter{HostID: host})
			must(err)
			return fmt.Sprint(found[0].ID)
		case strings.HasPrefix(path, "/api/v1/commands/:id"):
			cmd, err := db.CreateRemoteCommand(ctx, host, "apt", "update", "", "{}", "t", nil)
			must(err)
			return cmd.ID
		case strings.HasPrefix(path, "/api/v1/release-trackers/:id"):
			tracker, err := db.CreateReleaseTracker(ctx, models.ReleaseTracker{Name: "t", TrackerType: "docker", DockerImage: "i", DockerTag: "1", HostID: host})
			must(err)
			return tracker.ID
		case strings.HasPrefix(path, "/api/v1/hosts/:id"):
			return host
		}
		return "00000000-0000-0000-0000-000000000000"
	}
	body := func(path, host string) string {
		switch path {
		case "/api/v1/docker/command":
			return fmt.Sprintf(`{"host_id":%q,"container_name":"c","action":"restart"}`, host)
		case "/api/v1/apt/command":
			return fmt.Sprintf(`{"host_ids":[%q],"command":"update"}`, host)
		case "/api/v1/system/journalctl", "/api/v1/system/service":
			return fmt.Sprintf(`{"host_id":%q,"service_name":"ssh","action":"status"}`, host)
		case "/api/v1/system/processes":
			return fmt.Sprintf(`{"host_id":%q}`, host)
		case "/api/v1/exposure/findings/:id/ack":
			return `{"reason":"accepted"}`
		}
		return "{}"
	}

	limited := func(username string) []models.HostPermission {
		must(db.SetHostPermission(ctx, username, operated, "operator"))
		must(db.SetHostPermission(ctx, username, viewed, "viewer"))
		perms, err := db.ListUserHostPermissions(ctx, username)
		must(err)
		return perms
	}
	for _, account := range []struct {
		name, role string
		limited    bool
	}{
		{"viewer", models.RoleViewer, false},
		{"operator", models.RoleOperator, false},
		{"limited-viewer", models.RoleViewer, true},
		{"limited-operator", models.RoleOperator, true},
	} {
		must(db.CreateUser(ctx, account.name, "x", account.role))
		var perms []models.HostPermission
		if account.limited {
			perms = limited(account.name)
		}
		access := authz.Access(account.role, perms)
		token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
			"sub": account.name, "role": account.role, "exp": time.Now().Add(time.Hour).Unix(),
		}).SignedString([]byte(cfg.JWTSecret))
		must(err)

		for _, ri := range r.Routes() {
			if !strings.HasPrefix(ri.Path, "/api/v1/") || strings.HasPrefix(ri.Path, "/api/v1/ws/") {
				continue
			}
			action := actionOf(t, ri.Method, ri.Path)
			for _, host := range []string{operated, viewed, hidden} {
				if action == nil && host == hidden && account.limited {
					continue // reads: TestHostScopeReads
				}
				segments := strings.Split(ri.Path, "/")
				for i, s := range segments {
					if s == ":id" {
						segments[i] = objectOf(ri.Path, host)
					} else if strings.HasPrefix(s, ":") {
						segments[i] = "00000000-0000-0000-0000-000000000000"
					}
				}
				reqCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
				req := httptest.NewRequestWithContext(reqCtx, ri.Method, strings.Join(segments, "/"), strings.NewReader(body(ri.Path, host)))
				req.Header.Set("Authorization", "Bearer "+token)
				w := httptest.NewRecorder()
				r.ServeHTTP(w, req)
				cancel()

				refused := w.Code == http.StatusForbidden
				switch {
				case action == nil && refused:
					t.Errorf("%s %s refuses %s: list it under an action of internal/authz", ri.Method, ri.Path, account.name)
				case action != nil && refused == authz.Allows(access, action.Name, host):
					t.Errorf("%s %s as %s on %s answers %d, but %s is granted: %v", ri.Method, ri.Path, account.name, host, w.Code, action.Name, refused)
				}
			}
		}
	}

	registered := map[string]bool{}
	for _, ri := range r.Routes() {
		if a := actionOf(t, ri.Method, ri.Path); a != nil {
			registered[a.Name] = true
		}
	}
	for _, a := range authz.Actions {
		if !registered[a.Name] {
			t.Errorf("no route belongs to %s", a.Name)
		}
	}
}

func TestAuthzAccess(t *testing.T) {
	admin := authz.Access(models.RoleAdmin, []models.HostPermission{{HostID: "h", Level: "viewer"}})
	if admin.Restricted || len(admin.Actions) != len(authz.Actions) {
		t.Errorf("an administrator is never limited: %+v", admin)
	}
	if got := authz.Access("unknown", nil).Actions; len(got) != 0 {
		t.Errorf("an unknown role is granted %v", got)
	}
	limited := authz.Access(models.RoleViewer, []models.HostPermission{{HostID: "h", Level: "operator"}})
	if !authz.Allows(limited, "tasks.manage", "h") || authz.Allows(limited, "docker.run", "h") || slices.Contains(limited.Actions, "tasks.manage") {
		t.Errorf("limited viewer: %+v", limited)
	}
}
