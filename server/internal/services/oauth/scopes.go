package oauth

import (
	"slices"
	"strings"
)

// Rights an access token can carry, one per domain, all read-only. The account
// chooses among those the client asks for.
const (
	ScopeInventory  = "inventory:read"
	ScopeHosts      = "hosts:read"
	ScopeContainers = "containers:read"
	ScopeAlerts     = "alerts:read"
	ScopeUPS        = "ups:read"
	ScopeMonitoring = "monitoring:read"
	ScopeProxmox    = "proxmox:read"

	// scopeOffline is accepted from clients that ask for it. Refresh tokens are
	// issued either way.
	scopeOffline = "offline_access"
)

// Scopes lists the rights, in the order they are shown.
func Scopes() []string {
	return []string{ScopeInventory, ScopeHosts, ScopeContainers, ScopeAlerts, ScopeUPS, ScopeMonitoring, ScopeProxmox}
}

// requestedScopes keeps what a request asks for and exists (RFC 6749 section
// 3.3). A request that names nothing asks for everything; one that names only
// unknown scopes gets an empty list, which the library refuses.
func requestedScopes(asked []string) []string {
	if len(asked) == 0 {
		return Scopes()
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
