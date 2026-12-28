// Package authz describes, for the interface, what an account may do. It is a
// description only: each route enforces its own rights, and
// api/authz_integration_test.go walks every route to prove that both agree.
package authz

import (
	"slices"

	"github.com/serversupervisor/server/internal/models"
)

// Action is one right shown or hidden by the interface.
type Action struct {
	Name string
	// Role is the lowest global role that grants the action.
	Role string
	// PerHost: an account limited to some hosts holds the action only on those
	// where its level is "operator".
	PerHost bool
	// AnyRole, with PerHost: the level on the host is enough for a limited
	// account, whatever its global role.
	AnyRole bool
	// Fleet: the action touches every host at once, so an account limited to
	// some hosts never holds it.
	Fleet bool
	// Routes the action opens ("METHOD /path" below /api/v1). A path ending in
	// "/*" covers everything below it.
	Routes []string
}

// Actions is the complete list. A route that refuses a role and is missing here
// fails the integration test.
var Actions = []Action{
	{Name: "hosts.manage", Role: models.RoleAdmin, Routes: []string{
		"POST /hosts", "POST /hosts/bulk", "POST /hosts/discover", "PATCH /hosts/:id", "DELETE /hosts/:id",
		"POST /hosts/:id/rotate-key", "GET /discovery/*", "POST /discovery/*",
	}},
	{Name: "hosts.permissions", Role: models.RoleAdmin, Routes: []string{
		"GET /hosts/:id/permissions", "PUT /hosts/:id/permissions/:username", "DELETE /hosts/:id/permissions/:username",
	}},
	{Name: "hosts.groups", Role: models.RoleAdmin, Routes: []string{
		"GET /host-groups", "POST /host-groups", "PUT /host-groups/:id", "DELETE /host-groups/:id",
	}},
	{Name: "hosts.agent.update", Role: models.RoleOperator, PerHost: true, Routes: []string{"POST /hosts/:id/agent/update"}},
	{Name: "inventory.agents", Role: models.RoleAdmin, Routes: []string{
		"GET /inventory/agents", "POST /inventory/agents", "DELETE /inventory/agents/:id",
		"POST /inventory/agents/:id/token", "DELETE /inventory/agents/:id/token",
	}},
	{Name: "docker.run", Role: models.RoleOperator, PerHost: true, Routes: []string{"POST /docker/command"}},
	{Name: "apt.run", Role: models.RoleOperator, PerHost: true, Routes: []string{
		"POST /apt/command", "POST /hosts/:id/apt/repositories/fix",
	}},
	{Name: "apt.unattended", Role: models.RoleOperator, PerHost: true, AnyRole: true, Routes: []string{
		"PUT /hosts/:id/apt/unattended-upgrades", "POST /hosts/:id/apt/unattended-upgrades/install",
		"POST /hosts/:id/apt/unattended-upgrades/run-now",
	}},
	{Name: "system.run", Role: models.RoleOperator, PerHost: true, Routes: []string{
		"POST /system/journalctl", "POST /system/service", "POST /system/processes",
	}},
	{Name: "tasks.manage", Role: models.RoleOperator, PerHost: true, AnyRole: true, Routes: []string{
		"POST /hosts/:id/scheduled-tasks", "PUT /scheduled-tasks/:id", "DELETE /scheduled-tasks/:id",
		"POST /scheduled-tasks/:id/run", "POST /hosts/:id/custom-tasks/:taskId/run",
	}},
	{Name: "backup.run", Role: models.RoleOperator, PerHost: true, AnyRole: true, Routes: []string{"POST /hosts/:id/backup/run"}},
	{Name: "exposure.ack", Role: models.RoleOperator, PerHost: true, AnyRole: true, Routes: []string{
		"POST /exposure/findings/:id/ack", "DELETE /exposure/findings/:id/ack",
	}},
	{Name: "maintenance.manage", Role: models.RoleOperator, PerHost: true, AnyRole: true, Routes: []string{
		"POST /hosts/:id/maintenance-windows", "DELETE /maintenance-windows/:id",
	}},
	{Name: "maintenance.global", Role: models.RoleAdmin, Routes: []string{"POST /maintenance-windows/global"}},
	{Name: "alerts.manage", Role: models.RoleAdmin, Routes: []string{
		"POST /alert-rules", "POST /alert-rules/test", "POST /alert-rules/test/logs", "GET /alert-rules/:id",
		"PATCH /alert-rules/:id", "DELETE /alert-rules/:id", "GET /alert-rules/capabilities/*",
		"GET /hosts/:id/capabilities", "POST /alert-rule-templates", "GET /alert-rule-templates/:id",
		"PATCH /alert-rule-templates/:id", "DELETE /alert-rule-templates/:id", "POST /alert-rule-templates/:id/apply",
	}},
	{Name: "alerts.incidents", Role: models.RoleAdmin, Routes: []string{
		"POST /alerts/incidents/:id/ack", "POST /alerts/incidents/:id/resolve",
	}},
	{Name: "monitoring.manage", Role: models.RoleAdmin, Routes: []string{
		"POST /uptime/*", "PUT /uptime/*", "DELETE /uptime/*", "POST /ssl/*", "PUT /ssl/*", "DELETE /ssl/*",
	}},
	{Name: "npm.manage", Role: models.RoleAdmin, Routes: []string{
		"POST /npm/*", "PUT /npm/*", "PATCH /npm/*", "DELETE /npm/*",
	}},
	{Name: "network.layout", Role: models.RoleOperator, Fleet: true, Routes: []string{"PUT /network/config"}},
	{Name: "network.policy", Role: models.RoleAdmin, Routes: []string{
		"POST /network/policy/*", "PUT /network/policy/*", "DELETE /network/policy/*",
	}},
	{Name: "proxmox.connections", Role: models.RoleAdmin, Routes: []string{
		"GET /proxmox/instances", "GET /proxmox/instances/*", "POST /proxmox/instances", "POST /proxmox/instances/*",
		"PUT /proxmox/instances/*", "DELETE /proxmox/instances/*",
	}},
	{Name: "proxmox.firewall", Role: models.RoleAdmin, Routes: []string{
		"POST /proxmox/firewall/*", "PUT /proxmox/firewall/*", "DELETE /proxmox/firewall/*",
	}},
	{Name: "proxmox.links", Role: models.RoleAdmin, Routes: []string{
		"POST /proxmox/links", "PUT /proxmox/links/:id", "DELETE /proxmox/links/:id",
	}},
	{Name: "proxmox.nodes", Role: models.RoleAdmin, Routes: []string{
		"POST /proxmox/nodes/*", "PUT /proxmox/nodes/*",
	}},
	// Also the LXC and VNC consoles, which are WebSockets.
	{Name: "proxmox.guests", Role: models.RoleAdmin, Routes: []string{"POST /proxmox/guests/:id/action"}},
	{Name: "ups.manage", Role: models.RoleAdmin, Routes: []string{
		"GET /ups/connections", "POST /ups/connections", "POST /ups/connections/*", "PUT /ups/connections/:id",
		"DELETE /ups/connections/:id", "PUT /ups/:id/hosts", "DELETE /ups/:id",
	}},
	{Name: "ups.command", Role: models.RoleAdmin, Routes: []string{
		"GET /ups/:id/controls", "POST /ups/:id/commands", "PUT /ups/:id/variables",
	}},
	{Name: "weblogs.read", Role: models.RoleAdmin, Routes: []string{"GET /security/web-logs", "GET /security/web-logs/*"}},
	{Name: "weblogs.ban", Role: models.RoleAdmin, Routes: []string{
		"POST /security/web-logs/ip/:ip/decisions", "DELETE /security/web-logs/ip/:ip/decisions",
	}},
	{Name: "vulnwatch.read", Role: models.RoleAdmin, Routes: []string{
		"GET /security/watch/summary", "GET /security/watch/items", "GET /security/watch/runs", "GET /security/watch/context",
		"GET /security/watch/targets",
	}},
	{Name: "vulnwatch.manage", Role: models.RoleAdmin, Routes: []string{
		"PUT /security/watch/context", "PUT /security/watch/items/:id/decision", "DELETE /security/watch/items/:id/decision",
		"PUT /security/watch/items/:id/comment", "DELETE /security/watch/items/:id",
	}},
	{Name: "pullrequests.read", Role: models.RoleAdmin, Routes: []string{
		"GET /pull-requests/overview", "GET /pull-requests/items", "GET /pull-requests/items/:id",
	}},
	{Name: "pullrequests.manage", Role: models.RoleAdmin, Routes: []string{
		"POST /pull-requests/*", "PUT /pull-requests/*", "PATCH /pull-requests/*", "DELETE /pull-requests/*",
		"GET /pull-requests/accounts/:id/repositories",
	}},
	{Name: "commands.read", Role: models.RoleOperator, Routes: []string{"GET /audit/commands", "GET /commands/:id"}},
	{Name: "commands.cancel", Role: models.RoleOperator, PerHost: true, Routes: []string{"POST /commands/:id/cancel"}},
	{Name: "audit.read", Role: models.RoleAdmin, Routes: []string{
		"GET /audit/logs", "GET /audit/logs/export", "GET /audit/logs/user/:username", "GET /auth/login-events/admin",
	}},
	{Name: "releases.manage", Role: models.RoleAdmin, Routes: []string{
		"POST /release-trackers", "POST /release-trackers/bulk", "PUT /release-trackers/:id",
		"DELETE /release-trackers/:id", "POST /release-trackers/:id/check-now",
	}},
	{Name: "releases.run", Role: models.RoleOperator, PerHost: true, Routes: []string{"POST /release-trackers/:id/run"}},
	{Name: "webhooks.manage", Role: models.RoleAdmin, Routes: []string{
		"POST /webhooks/git", "PUT /webhooks/git/:id", "DELETE /webhooks/git/:id", "POST /webhooks/git/:id/regenerate-secret",
	}},
	{Name: "runbooks.manage", Role: models.RoleAdmin, Routes: []string{
		"GET /runbooks", "GET /runbooks/*", "POST /runbooks", "POST /runbooks/*", "PATCH /runbooks/*", "DELETE /runbooks/*",
	}},
	{Name: "users.manage", Role: models.RoleAdmin, Routes: []string{
		"GET /users", "POST /users", "PATCH /users/*", "PUT /users/*", "DELETE /users/*",
		"GET /api-keys", "GET /auth/security", "DELETE /auth/blocked-ips/:ip",
	}},
	{Name: "settings.manage", Role: models.RoleAdmin, Routes: []string{
		"GET /settings", "PUT /settings", "POST /settings/*", "GET /config", "PUT /config", "PUT /config/*",
		"DELETE /config/*", "GET /status-page", "PUT /status-page", "GET /logs/status",
		"GET /log-detection-rules", "POST /log-detection-rules", "PUT /log-detection-rules/*", "DELETE /log-detection-rules/*",
		"POST /registry-credentials", "PUT /registry-credentials/*", "DELETE /registry-credentials/*",
	}},
}

var rank = map[string]int{models.RoleViewer: 1, models.RoleOperator: 2, models.RoleAdmin: 3}

func roleGrants(role, needed string) bool { return rank[role] > 0 && rank[role] >= rank[needed] }

// Access returns what an account may do, from its role and its per-host
// entries. An account without any entry is not limited, as in
// handlers.requireHostAccess.
func Access(role string, perms []models.HostPermission) models.AccountAccess {
	access := models.AccountAccess{
		Actions:    []string{},
		Restricted: role != models.RoleAdmin && len(perms) > 0,
		Hosts:      map[string][]string{},
	}
	for _, a := range Actions {
		if roleGrants(role, a.Role) && (!access.Restricted || !a.PerHost && !a.Fleet) {
			access.Actions = append(access.Actions, a.Name)
		}
	}
	if !access.Restricted {
		return access
	}
	for _, p := range perms {
		actions := []string{}
		for _, a := range Actions {
			if a.PerHost && p.Level == models.RoleOperator && (a.AnyRole || roleGrants(role, a.Role)) {
				actions = append(actions, a.Name)
			}
		}
		access.Hosts[p.HostID] = actions
	}
	return access
}

// Allows reports whether access grants action, on hostID when it is limited
// to some hosts.
func Allows(access models.AccountAccess, action, hostID string) bool {
	return slices.Contains(access.Actions, action) || slices.Contains(access.Hosts[hostID], action)
}
