package oauth

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/pquerna/otp/totp"

	"github.com/serversupervisor/server/internal/apperr"
	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/models"
)

// grant gives an application the given rights of an account, through the consent.
func (b *bench) grant(name, secret string, scopes ...string) (tokens, models.OAuthGrant) {
	b.t.Helper()
	code, err := totp.GenerateCode(secret, b.svc.now())
	if err != nil {
		b.t.Fatal(err)
	}
	to, err := b.svc.Approve(context.Background(), Actor{Username: name, IP: "192.0.2.1"},
		b.request(params("scope", strings.Join(scopes, " ")+" offline_access")), scopes, Proof{Code: code})
	if err != nil {
		b.t.Fatalf("approve: %v", err)
	}
	u, err := url.Parse(to)
	if err != nil {
		b.t.Fatal(err)
	}
	got := b.ok(exchange(u.Query().Get("code")))
	return got, b.listed(name)
}

// listed is the only authorization of an account, as the account sees it.
func (b *bench) listed(name string) models.OAuthGrant {
	b.t.Helper()
	a, err := b.svc.Access(context.Background(), name, false)
	if err != nil || len(a.Grants) != 1 {
		b.t.Fatalf("authorizations of %s: %+v, %v", name, a, err)
	}
	return a.Grants[0]
}

// rights are the rights the token carries now.
func (b *bench) rights(token string) string {
	b.t.Helper()
	p, err := b.svc.Authenticate(context.Background(), token, "192.0.2.9")
	if err != nil {
		b.t.Fatal(err)
	}
	return strings.Join(p.Scopes, " ")
}

func (b *bench) audited() []string {
	b.t.Helper()
	logs, err := b.db.GetAuditLogs(context.Background(), 100, 0, database.AuditLogFilter{})
	if err != nil {
		b.t.Fatal(err)
	}
	var out []string
	for _, l := range logs {
		if l.Action == "oauth_grant_rights" {
			out = append(out, l.Username+" "+l.Status+" "+l.Details)
		}
	}
	return out
}

func wantStatus(t *testing.T, err error, status int, code, what string) {
	t.Helper()
	if e := apperr.From(err); err == nil || e.HTTPStatus != status || code != "" && e.I18nKey != code {
		t.Errorf("%s: %v, want %d %s", what, err, status, code)
	}
}

func TestRights_HolderAddsAndRemoves(t *testing.T) {
	b := newBench(t)
	ctx := context.Background()
	remy := Actor{Username: "remy", IP: "192.0.2.1"}
	first, g := b.grant("remy", b.secret, ScopeInventory)
	if !slices.Equal(g.Choices, Scopes()) {
		t.Errorf("choices of an admin holder: %v", g.Choices)
	}

	more := RightsChange{Scopes: []string{ScopeInventory, ScopeAlerts}, SeenScope: g.Scope}
	wantStatus(t, b.svc.SetRights(ctx, remy, true, g.ID, more), 400, "", "adding without a second factor")
	more.Proof = Proof{Code: "000000"}
	wantStatus(t, b.svc.SetRights(ctx, remy, true, g.ID, more), 400, "", "adding with a wrong code")
	if got := b.rights(first.Access); got != ScopeInventory {
		t.Fatalf("rights after refused additions: %s", got)
	}
	more.Proof = b.totp()
	if err := b.svc.SetRights(ctx, remy, true, g.ID, more); err != nil {
		t.Fatal(err)
	}
	// The token issued before follows.
	if got := b.rights(first.Access); got != "inventory:read alerts:read" {
		t.Errorf("rights after the addition: %s", got)
	}
	g = b.listed("remy")
	if g.Scope != "inventory:read alerts:read offline_access" {
		t.Errorf("stored scope: %q", g.Scope)
	}
	// The client refreshes with the list it first asked for.
	second := b.ok(refresh(first.Refresh, "scope", "inventory:read offline_access"))

	// Removing needs no second factor.
	if err := b.svc.SetRights(ctx, remy, true, g.ID, RightsChange{Scopes: []string{ScopeAlerts}, SeenScope: g.Scope}); err != nil {
		t.Fatal(err)
	}
	if got := b.rights(second.Access); got != ScopeAlerts {
		t.Errorf("rights after the removal: %s", got)
	}
	// Asking for the removed right does not disconnect the client, nor give it back.
	third := b.ok(refresh(second.Refresh, "scope", "inventory:read alerts:read offline_access"))
	if third.Scope != "alerts:read offline_access" || b.rights(third.Access) != ScopeAlerts {
		t.Errorf("refresh after the removal: %q", third.Scope)
	}

	logs := b.audited()
	if len(logs) != 4 || !strings.HasPrefix(logs[0], "remy success ") ||
		!strings.Contains(logs[0], `application="Claude" grant="`+g.ID+`" account="remy" added="" removed="inventory:read"`) ||
		!strings.Contains(logs[1], `added="alerts:read" removed=""`) || !strings.HasPrefix(logs[1], "remy success ") ||
		!strings.Contains(logs[2], `reason=second_factor`) || !strings.HasPrefix(logs[3], "remy failed ") {
		t.Errorf("audit: %q", logs)
	}
	for _, l := range logs {
		if strings.Contains(l, "000000") || strings.Contains(l, more.Proof.Code) {
			t.Errorf("a code is in the audit: %s", l)
		}
	}
}

func TestRights_Rules(t *testing.T) {
	b := newBench(t)
	ctx := context.Background()
	remy := Actor{Username: "remy", IP: "192.0.2.1"}
	annSecret := b.account("ann", models.RoleViewer)
	b.allow("ann", true)
	bobSecret := b.account("bob", models.RoleViewer)
	b.allow("bob", true)
	tok, ann := b.grant("ann", annSecret, ScopeInventory, ScopeHosts)
	b.grant("bob", bobSecret, ScopeInventory)
	annActor := Actor{Username: "ann", IP: "192.0.2.2"}

	if slices.Contains(ann.Choices, ScopeVulnRead) || slices.Contains(ann.Choices, ScopeRepositories) || !slices.Contains(ann.Choices, ScopeAlerts) {
		t.Errorf("choices of a viewer: %v", ann.Choices)
	}
	seenByAdmin, err := b.svc.Access(ctx, "remy", true)
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range seenByAdmin.Grants {
		if g.ID == ann.ID && !slices.Equal(g.Choices, []string{ScopeInventory, ScopeHosts}) {
			t.Errorf("choices offered to an admin on another's access: %v", g.Choices)
		}
	}
	if !seenByAdmin.MFA.TOTP {
		t.Error("the second factors of the account are not told")
	}

	ask := func(seen string, scopes ...string) RightsChange {
		return RightsChange{Scopes: scopes, SeenScope: seen, Proof: b.totp()}
	}
	wantStatus(t, b.svc.SetRights(ctx, remy, true, ann.ID, ask(ann.Scope, ScopeInventory, ScopeHosts, ScopeAlerts)),
		403, apperr.CodeOAuthAddByHolder, "admin adding to another account")
	wantStatus(t, b.svc.SetRights(ctx, Actor{Username: "bob"}, false, ann.ID, ask(ann.Scope, ScopeInventory)),
		404, apperr.CodeOAuthGrantNotFound, "another account's access")
	for _, admin := range []bool{true, false} {
		wantStatus(t, b.svc.SetRights(ctx, remy, admin, "nope", ask(ann.Scope, ScopeInventory)), 404, apperr.CodeOAuthGrantNotFound, "unknown access")
	}
	wantStatus(t, b.svc.SetRights(ctx, annActor, false, ann.ID, ask(ann.Scope, ScopeInventory, ScopeVulnRead)),
		400, apperr.CodeOAuthScopeNotAllowed, "viewer asking for an administrator right")
	wantStatus(t, b.svc.SetRights(ctx, remy, true, ann.ID, ask(ann.Scope, ScopeRepositories)),
		400, apperr.CodeOAuthScopeNotAllowed, "administrator right on a viewer's access")
	wantStatus(t, b.svc.SetRights(ctx, annActor, false, ann.ID, ask(ann.Scope, ScopeInventory, "admin")),
		400, apperr.CodeOAuthScopeNotAllowed, "unknown scope")
	wantStatus(t, b.svc.SetRights(ctx, annActor, false, ann.ID, ask(ann.Scope)), 400, apperr.CodeOAuthKeepOneRight, "removing everything")
	wantStatus(t, b.svc.SetRights(ctx, annActor, false, ann.ID, ask("inventory:read", ScopeInventory)),
		409, apperr.CodeOAuthRightsChanged, "rights that are not the ones shown")
	if got := b.rights(tok.Access); got != "inventory:read hosts:read" {
		t.Fatalf("rights after refusals: %s", got)
	}

	// The same rights change nothing and leave no trace.
	before := len(b.audited())
	if err := b.svc.SetRights(ctx, annActor, false, ann.ID, RightsChange{Scopes: []string{ScopeHosts, ScopeInventory}, SeenScope: ann.Scope}); err != nil || len(b.audited()) != before {
		t.Errorf("unchanged rights: %v, %d entries", err, len(b.audited()))
	}

	// An admin removes from another account's access, with no second factor.
	if err := b.svc.SetRights(ctx, remy, true, ann.ID, RightsChange{Scopes: []string{ScopeHosts}, SeenScope: ann.Scope}); err != nil {
		t.Fatal(err)
	}
	if got := b.rights(tok.Access); got != ScopeHosts {
		t.Errorf("rights after the admin's removal: %s", got)
	}
	if logs := b.audited(); !strings.HasPrefix(logs[0], "remy success ") || !strings.Contains(logs[0], `account="ann"`) {
		t.Errorf("audit of the admin's removal: %q", logs[0])
	}

	if err := b.svc.Revoke(ctx, annActor, false, ann.ID); err != nil {
		t.Fatal(err)
	}
	wantStatus(t, b.svc.SetRights(ctx, annActor, false, ann.ID, ask("hosts:read offline_access", ScopeAlerts)),
		404, apperr.CodeOAuthGrantNotFound, "revoked access")
}

func TestRights_AddingTakesWhatTheConsentTakes(t *testing.T) {
	b := newBench(t)
	ctx := context.Background()
	remy := Actor{Username: "remy", IP: "192.0.2.1"}
	_, g := b.grant("remy", b.secret, ScopeVulnRead, ScopeVulnWrite)

	wantStatus(t, b.svc.SetRights(ctx, remy, true, g.ID, RightsChange{Scopes: []string{ScopeVulnWrite}, SeenScope: g.Scope}),
		400, apperr.CodeOAuthWriteNeedsRead, "writing without reading")

	add := RightsChange{Scopes: []string{ScopeVulnRead, ScopeAlerts}, SeenScope: g.Scope}
	for range 5 {
		add.Proof = Proof{Code: "000000"}
		_ = b.svc.SetRights(ctx, remy, true, g.ID, add)
	}
	add.Proof = b.totp()
	wantStatus(t, b.svc.SetRights(ctx, remy, true, g.ID, add), 429, "", "right code after five wrong ones")

	// The second factor is off: nothing can be added.
	u, err := b.db.GetUserByUsername(ctx, "remy")
	if err != nil {
		t.Fatal(err)
	}
	if err := b.db.SetUserTOTPSecret(ctx, u.ID, "", "[]", false); err != nil {
		t.Fatal(err)
	}
	wantStatus(t, b.svc.SetRights(ctx, remy, true, g.ID, add), 403, apperr.CodeOAuthMFARequired, "no second factor")

	// Without the right to authorize, only the held rights are offered. Removing
	// the right revokes the accesses, so the row is set by hand.
	if _, err := b.db.Exec(ctx, `UPDATE users SET can_authorize_mcp = false WHERE username = 'remy'`); err != nil {
		t.Fatal(err)
	}
	if got := b.listed("remy").Choices; !slices.Equal(got, []string{ScopeVulnRead, ScopeVulnWrite}) {
		t.Errorf("choices without the right: %v", got)
	}
	wantStatus(t, b.svc.SetRights(ctx, remy, true, g.ID, add), 403, apperr.CodeOAuthNotAllowed, "account without the right")
}

// The row is locked and read again: a change made since the list was read wins.
func TestRights_StoreRefusesStaleAndEndedRows(t *testing.T) {
	b := newBench(t)
	ctx := context.Background()
	_, g := b.grant("remy", b.secret, ScopeInventory)
	change := database.OAuthScopeChange{ID: g.ID, Seen: "hosts:read", Scope: "alerts:read", Actor: "remy", Now: b.svc.now()}
	if err := b.db.UpdateOAuthGrantScope(ctx, change); !errors.Is(err, database.ErrOAuthScopeChanged) {
		t.Errorf("stale: %v", err)
	}
	change.Seen, change.Now = g.Scope, g.ExpiresAt
	if err := b.db.UpdateOAuthGrantScope(ctx, change); !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("expired: %v", err)
	}
	// The change and its entry go together.
	change.Now, change.Actor = b.svc.now(), strings.Repeat("x", 400)
	if err := b.db.UpdateOAuthGrantScope(ctx, change); err == nil {
		t.Error("a change was accepted without its audit entry")
	}
	if got := b.listed("remy").Scope; got != g.Scope || len(b.audited()) != 0 {
		t.Errorf("after refused changes: %q, %q", got, b.audited())
	}
}
