package handlers

import (
	"context"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/serversupervisor/server/internal/apperr"
	"github.com/serversupervisor/server/internal/hostscope"
	"github.com/serversupervisor/server/internal/models"
)

// hostAccessReader is the slice of *database.DB requireHostAccess needs. It is
// an interface so the authorization decision can be unit-tested without a
// database.
type hostAccessReader interface {
	GetHostAccess(ctx context.Context, username, hostID string) (restricted bool, level string, err error)
}

// requireHostAccess enforces host-level authorization for handlers that accept
// host_id in request payloads (not path params covered by middleware).
func requireHostAccess(c *gin.Context, db hostAccessReader, hostID string, requiredLevel string) bool {
	role := c.GetString("role")
	if role == models.RoleAdmin {
		return true
	}

	if hostID == "" {
		respondError(c, apperr.Validation("host_id required"))
		return false
	}

	username := c.GetString("username")
	restricted, level, err := db.GetHostAccess(c.Request.Context(), username, hostID)
	if err != nil {
		respondError(c, apperr.Failed("failed to validate host permissions"))
		return false
	}

	// Backward compatibility: users without explicit per-host entries keep
	// role-based access. That fallback must still honour the global role: a
	// viewer with no host_permissions rows must not reach operator-level
	// mutations (issue #485).
	if !restricted {
		if requiredLevel == "operator" && role != models.RoleOperator {
			respondError(c, apperr.Forbidden("operator role required"))
			return false
		}
		return true
	}

	if level == "" {
		respondError(c, apperr.Forbidden("host access denied"))
		return false
	}

	if requiredLevel == "operator" && level != "operator" {
		respondError(c, apperr.Forbidden("operator host permission required"))
		return false
	}

	return true
}

// hostAccessKey holds the hostscope.Reader installed by HostScopeMiddleware.
const hostAccessKey = "host_access"

// HostScopeMiddleware gives the handlers of a route group what callerScope
// needs, and closes every "/hosts/:id" route to accounts limited to other
// hosts. A new route below it is covered without having to ask for it; a
// mutation still states its own level (requireHostAccess, or
// HostPermissionMiddleware "operator").
func HostScopeMiddleware(db hostscope.Reader, viewer gin.HandlerFunc) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Set(hostAccessKey, db)
		if path := c.FullPath(); strings.Contains(path, "/hosts/:id/") || strings.HasSuffix(path, "/hosts/:id") {
			viewer(c)
			return
		}
		c.Next()
	}
}

// callerScope returns the hosts the caller may see: the list-filtering
// counterpart to requireHostAccess. It has answered when ok is false.
func callerScope(c *gin.Context) (scope hostscope.Scope, ok bool) {
	if c.GetString("role") == models.RoleAdmin {
		return hostscope.All(), true
	}
	access, _ := c.Get(hostAccessKey)
	db, found := access.(hostscope.Reader)
	if !found {
		respondError(c, apperr.Failed("failed to validate host permissions"))
		return scope, false
	}
	scope, err := hostscope.Resolve(c.Request.Context(), db, c.GetString("role"), c.GetString("username"))
	if err != nil {
		respondError(c, apperr.Failed("failed to validate host permissions"))
		return scope, false
	}
	return scope, true
}

// callerSees reports whether the caller may see an object of hostID; it has
// answered "not found", as for an object that does not exist, when false. An
// object without a host is visible.
func callerSees(c *gin.Context, hostID string) bool {
	scope, ok := callerScope(c)
	if !ok {
		return false
	}
	if !scope.AllowsOptional(hostID) {
		respondError(c, apperr.NotFound("not found"))
		return false
	}
	return true
}

// resolvableHostID picks the host a host scope check applies to: the
// enrichment-resolved LinkHostID when present, else the raw HostID — unless
// that's a synthetic (Proxmox/Docker/synthetic-probe/UPS) identifier this MVP
// doesn't resolve to a real host, in which case it's treated as unscopable
// and hidden from restricted users.
func resolvableHostID(hostID, linkHostID string) string {
	if linkHostID != "" {
		return linkHostID
	}
	if strings.HasPrefix(hostID, "docker:") || strings.HasPrefix(hostID, "proxmox:") || strings.HasPrefix(hostID, "synthetic:") || strings.HasPrefix(hostID, models.UPSTargetPrefix) {
		return ""
	}
	return hostID
}
