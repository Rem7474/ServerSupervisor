package oauth

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/serversupervisor/server/internal/apperr"
	"github.com/serversupervisor/server/internal/models"
)

// The rights of the security watch are for administrators: offered, granted and
// honoured only for them, and writing only with reading.
func TestSecurityWatchScopes(t *testing.T) {
	b := newBench(t)
	ctx := context.Background()
	asked := params("scope", "inventory:read vulnerabilities:read vulnerabilities:write offline_access")
	remy := Actor{Username: "remy"}

	view, err := b.svc.Request(ctx, "remy", b.request(asked))
	if err != nil || view.Scope != "inventory:read vulnerabilities:read vulnerabilities:write offline_access" {
		t.Fatalf("an administrator is offered them: %+v, %v", view, err)
	}

	// Asking to write offers to read as well: neither alone could be approved.
	view, err = b.svc.Request(ctx, "remy", b.request(params("scope", "vulnerabilities:write")))
	if err != nil || view.Scope != "vulnerabilities:read vulnerabilities:write" {
		t.Errorf("write asked alone: %+v, %v", view, err)
	}

	writeOnly := []string{ScopeInventory, ScopeVulnWrite}
	_, err = b.svc.Approve(ctx, remy, b.request(asked), writeOnly, b.totp())
	if e := apperr.From(err); err == nil || e.HTTPStatus != 400 || e.I18nKey != apperr.CodeOAuthWriteNeedsRead {
		t.Errorf("write without read: %v", err)
	}

	tok := b.ok(exchange(b.code(asked)))
	p, err := b.svc.Authenticate(ctx, tok.Access, "")
	if err != nil || !slices.Equal(p.Scopes, []string{ScopeInventory, ScopeVulnRead, ScopeVulnWrite}) || p.ClientName != "Claude" {
		t.Fatalf("granted: %+v, %v", p, err)
	}

	// A demoted account loses them at once, and only them.
	u, err := b.db.GetUserByUsername(ctx, "remy")
	if err != nil {
		t.Fatal(err)
	}
	if err := b.db.UpdateUserRole(ctx, u.ID, models.RoleOperator); err != nil {
		t.Fatal(err)
	}
	p, err = b.svc.Authenticate(ctx, tok.Access, "")
	if err != nil || !slices.Equal(p.Scopes, []string{ScopeInventory}) {
		t.Errorf("demoted: %+v, %v", p, err)
	}

	view, err = b.svc.Request(ctx, "remy", b.request(asked))
	if err != nil || view.Scope != "inventory:read offline_access" {
		t.Errorf("not offered to a non-administrator: %+v, %v", view, err)
	}
	// Accepting them anyway grants nothing of them.
	got := b.ok(exchange(b.code(asked)))
	if strings.Contains(got.Scope, "vulnerabilities") || !strings.Contains(got.Scope, ScopeInventory) {
		t.Errorf("granted to a non-administrator: %q", got.Scope)
	}
}
