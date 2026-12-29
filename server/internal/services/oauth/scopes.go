package oauth

import (
	"slices"
	"strings"

	"github.com/serversupervisor/server/internal/models"
)

// Rights an access token can carry, each for one domain. The account chooses
// among those the client asks for. All read, except ScopeVulnWrite, which writes
// the security watch and nothing else: the examinations of pull requests are
// part of it, and need ScopeRepositories too.
const (
	ScopeInventory  = "inventory:read"
	ScopeHosts      = "hosts:read"
	ScopeContainers = "containers:read"
	ScopeAlerts     = "alerts:read"
	ScopeUPS        = "ups:read"
	ScopeMonitoring = "monitoring:read"
	ScopeProxmox    = "proxmox:read"
	// ScopeRepositories reads the pull requests and Dependabot alerts of the
	// repositories the owner made visible.
	ScopeRepositories = "repositories:read"
	ScopeVulnRead     = "vulnerabilities:read"
	ScopeVulnWrite    = "vulnerabilities:write"

	// scopeOffline is accepted from clients that ask for it. Refresh tokens are
	// issued either way.
	scopeOffline = "offline_access"
)

// Scopes lists the rights, in the order they are shown.
func Scopes() []string {
	return []string{ScopeInventory, ScopeHosts, ScopeContainers, ScopeAlerts, ScopeUPS, ScopeMonitoring, ScopeProxmox, ScopeRepositories, ScopeVulnRead, ScopeVulnWrite}
}

// roleScopes drops the rights an account of this role may not give or use: the
// security watch and the repositories are for administrators.
func roleScopes(role string, scopes []string) []string {
	if role == models.RoleAdmin {
		return scopes
	}
	return slices.DeleteFunc(slices.Clone(scopes), func(s string) bool { return s == ScopeRepositories || s == ScopeVulnRead || s == ScopeVulnWrite })
}

// requestedScopes keeps what a request asks for and exists (RFC 6749 section
// 3.3). A request that names nothing asks for everything; one that names only
// unknown scopes gets an empty list, which the library refuses. Writing the
// security watch is only granted with reading it, so asking to write offers both.
func requestedScopes(asked []string) []string {
	if len(asked) == 0 {
		return Scopes()
	}
	if slices.Contains(asked, ScopeVulnWrite) {
		asked = append(slices.Clone(asked), ScopeVulnRead)
	}
	kept := keepScopes(Scopes(), asked)
	if len(kept) > 0 && slices.Contains(asked, scopeOffline) {
		kept = append(kept, scopeOffline)
	}
	return kept
}

// grantedScopes is what the account accepts of a request, or an empty string
// when it accepts no right of it.
func grantedScopes(requested string, accepted []string) string {
	asked := strings.Fields(requested)
	kept := keepScopes(keepScopes(Scopes(), asked), accepted)
	if len(kept) > 0 && slices.Contains(asked, scopeOffline) {
		kept = append(kept, scopeOffline)
	}
	return strings.Join(kept, " ")
}

func keepScopes(all, wanted []string) []string {
	var kept []string
	for _, s := range all {
		if slices.Contains(wanted, s) {
			kept = append(kept, s)
		}
	}
	return kept
}
