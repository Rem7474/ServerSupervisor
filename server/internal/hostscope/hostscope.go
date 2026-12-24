// Package hostscope tells which hosts an account may see. An account with
// host_permissions entries is limited to those hosts, on every read: REST
// lists, single objects and WebSocket snapshots.
package hostscope

import (
	"context"

	"github.com/serversupervisor/server/internal/models"
)

// Reader is the slice of *database.DB a Scope is resolved from.
type Reader interface {
	ListUserHostPermissions(ctx context.Context, username string) ([]models.HostPermission, error)
}

// Scope is the set of hosts an account may see. The zero value sees none.
type Scope struct {
	all   bool
	hosts map[string]bool
}

// All is the scope of an account that is not limited.
func All() Scope { return Scope{all: true} }

// Of is the scope of an account limited to ids.
func Of(ids ...string) Scope {
	s := Scope{hosts: make(map[string]bool, len(ids))}
	for _, id := range ids {
		s.hosts[id] = true
	}
	return s
}

// Resolve reads the scope of an account. Administrators, and accounts without
// any entry, are not limited.
func Resolve(ctx context.Context, db Reader, role, username string) (Scope, error) {
	if role == models.RoleAdmin {
		return All(), nil
	}
	perms, err := db.ListUserHostPermissions(ctx, username)
	if err != nil {
		return Scope{}, err
	}
	if len(perms) == 0 {
		return All(), nil
	}
	ids := make([]string, len(perms))
	for i, p := range perms {
		ids[i] = p.HostID
	}
	return Of(ids...), nil
}

// Limited reports whether the account sees only some hosts.
func (s Scope) Limited() bool { return !s.all }

// Allows reports whether hostID is visible. An empty id is not a visible host:
// it stands for something that could not be tied to one.
func (s Scope) Allows(hostID string) bool {
	return s.all || (hostID != "" && s.hosts[hostID])
}

// AllowsOptional is Allows for an object whose host is optional by design (a
// global maintenance window, a tracker without target): no host, nothing to hide.
func (s Scope) AllowsOptional(hostID string) bool {
	return hostID == "" || s.Allows(hostID)
}

// IDs returns the visible hosts, for a query. Nil means no limit; a limited
// scope is never nil.
func (s Scope) IDs() []string {
	if s.all {
		return nil
	}
	ids := make([]string, 0, len(s.hosts))
	for id := range s.hosts {
		ids = append(ids, id)
	}
	return ids
}

// Filter keeps the items whose host is allowed. It never changes items, which
// may be shared between accounts, and returns an empty list rather than nil
// when it filters.
func Filter[T any](s Scope, items []T, allowed func(T) bool) []T {
	if s.all {
		return items
	}
	kept := make([]T, 0, len(items))
	for _, item := range items {
		if allowed(item) {
			kept = append(kept, item)
		}
	}
	return kept
}

// FilterMap keeps the entries of a map keyed by host.
func FilterMap[T any](s Scope, byHost map[string]T) map[string]T {
	if s.all {
		return byHost
	}
	kept := make(map[string]T, len(s.hosts))
	for id := range s.hosts {
		if v, ok := byHost[id]; ok {
			kept[id] = v
		}
	}
	return kept
}
