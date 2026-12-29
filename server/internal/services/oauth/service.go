// Package oauth lets an account give an MCP client access to what it may see,
// with the rights it accepts. The server is both the authorization server and the protected resource: the
// protocol handling comes from zitadel/oidc, and this package supplies the
// rules it leaves out (accepted clients, strict redirect and PKCE checks,
// audience, consent, single-use codes, refresh token rotation).
//
// Everything issued is an opaque random string, checked in the database on each
// use, so a revocation takes effect at once.
package oauth

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/zitadel/oidc/v3/pkg/oidc"
	"github.com/zitadel/oidc/v3/pkg/op"

	"github.com/serversupervisor/server/internal/apperr"
	"github.com/serversupervisor/server/internal/config"
	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/models"
	"github.com/serversupervisor/server/internal/opaquetoken"
)

const (
	AuthorizePath = "/oauth/authorize"
	TokenPath     = "/oauth/token"
	// ConsentPath is the page of the web interface that asks the question.
	ConsentPath = "/oauth/consent"
	// ResourcePath is the MCP endpoint, the only audience of a token.
	ResourcePath = "/mcp"

	// Distinct prefixes keep each kind of secret out of the others' place.
	codePrefix    = "sso_"
	AccessPrefix  = "ssa_"
	refreshPrefix = "ssr_"

	requestTTL   = 10 * time.Minute
	codeTTL      = 60 * time.Second
	accessTTL    = 15 * time.Minute
	refreshTTL   = 45 * 24 * time.Hour
	refreshGrace = 30 * time.Second
	expiryNotice = 30 * 24 * time.Hour
)

// Repository is the data-access port. *database.DB satisfies it structurally.
type Repository interface {
	CreateOAuthClient(ctx context.Context, c database.OAuthClient, maxUnused int) error
	GetOAuthClient(ctx context.Context, id string) (*database.OAuthClient, error)
	CreateOAuthAuthRequest(ctx context.Context, r database.OAuthAuthRequest) error
	GetPendingOAuthAuthRequest(ctx context.Context, id string, now time.Time) (*database.OAuthAuthRequest, error)
	DecideOAuthAuthRequest(ctx context.Context, id string, userID int64, scope string, code *database.OAuthSecret, now time.Time) (bool, error)
	RedeemOAuthCode(ctx context.Context, p database.OAuthCodeRedemption) (*database.OAuthGrantRecord, error)
	RotateOAuthRefreshToken(ctx context.Context, p database.OAuthRotation) (*database.OAuthGrantRecord, error)
	GetOAuthAccessToken(ctx context.Context, prefix string, now time.Time) (*database.OAuthAccessRecord, error)
	TouchOAuthGrant(ctx context.Context, id, ip string, now time.Time) error
	ListActiveOAuthGrants(ctx context.Context, username string, now time.Time) ([]models.OAuthGrant, error)
	RevokeOAuthGrant(ctx context.Context, id, username, reason string, now time.Time) (string, error)
	UpdateOAuthGrantScope(ctx context.Context, c database.OAuthScopeChange) error
	ClaimExpiringOAuthGrants(ctx context.Context, before, now time.Time) ([]models.OAuthGrant, error)
	CleanOAuth(ctx context.Context, now time.Time) error
	GetUserByUsername(ctx context.Context, username string) (*models.User, error)
	ListUserHostPermissions(ctx context.Context, username string) ([]models.HostPermission, error)
	GetAllHosts(ctx context.Context) ([]models.Host, error)
	CreateAuditLog(ctx context.Context, username, action, hostID, ipAddress, details, status string) (int64, error)
}

// SecondFactor checks the second factor of a signed-in account. The
// authentication service implements it, with its limit on failed attempts.
type SecondFactor interface {
	SecondFactors(ctx context.Context, user *models.User) models.MFARequirement
	VerifySecondFactor(ctx context.Context, username, code, ip, userAgent string) error
	FinishSecondFactorWebAuthn(ctx context.Context, username, sessionToken string, answer []byte, ip, userAgent string) error
}

// Notifier tells the administrator about an authorization.
type Notifier interface {
	TokenReused(ctx context.Context, username, clientName string)
	Expiring(ctx context.Context, username, clientName string, at time.Time)
}

// Service holds the authorization use-cases.
type Service struct {
	repo    Repository
	cfg     *config.Config
	factors SecondFactor
	notify  Notifier
	clients *clientStore
	now     func() time.Time
}

func NewService(repo Repository, cfg *config.Config, factors SecondFactor, notify Notifier) *Service {
	return &Service{repo: repo, cfg: cfg, factors: factors, notify: notify, clients: newClientStore(cfg.MCPClientIDs), now: time.Now}
}

// Issuer identifies this authorization server.
func (s *Service) Issuer() string { return strings.TrimRight(s.cfg.BaseURL, "/") }

// Resource is the address of the connector and the audience of every token.
func (s *Service) Resource() string { return s.Issuer() + ResourcePath }

// --- Secrets --------------------------------------------------------------

func mac(key, token string) string {
	h := hmac.New(sha256.New, []byte(key))
	h.Write([]byte(token))
	return hex.EncodeToString(h.Sum(nil))
}

func (s *Service) issue(prefix string, expires time.Time) (token string, stored database.OAuthSecret) {
	token, lookup := opaquetoken.Generate(prefix)
	return token, database.OAuthSecret{Prefix: lookup, Hash: mac(s.cfg.OAuthTokenKey, token), ExpiresAt: expires}
}

// matcher accepts a hash made with the current key or, while a key is being
// replaced, with the previous one.
func (s *Service) matcher(token string) func(string) bool {
	return func(stored string) bool {
		ok := hmac.Equal([]byte(mac(s.cfg.OAuthTokenKey, token)), []byte(stored))
		if prev := s.cfg.OAuthTokenKeyPrevious; prev != "" && !ok {
			ok = hmac.Equal([]byte(mac(prev, token)), []byte(stored))
		}
		return ok
	}
}

func (s *Service) issuePair(grantExpires time.Time) (access, refresh string, stored database.OAuthTokens) {
	now := s.now()
	accessExpires, refreshExpires := now.Add(accessTTL), now.Add(refreshTTL)
	if grantExpires.Before(accessExpires) {
		accessExpires = grantExpires
	}
	if grantExpires.Before(refreshExpires) {
		refreshExpires = grantExpires
	}
	access, stored.Access = s.issue(AccessPrefix, accessExpires)
	refresh, stored.Refresh = s.issue(refreshPrefix, refreshExpires)
	return access, refresh, stored
}

func (s *Service) audit(ctx context.Context, username, action, details, status string) {
	if _, err := s.repo.CreateAuditLog(ctx, username, action, "", ipFrom(ctx), details, status); err != nil {
		slog.ErrorContext(ctx, "oauth audit failed", slog.String("action", action), slog.Any("err", err))
	}
}

// --- Consent --------------------------------------------------------------

// Actor is the signed-in account answering a request.
type Actor struct {
	Username, IP, UserAgent string
}

// Proof is the second factor given with the approval: a code, or the answer of
// a security key.
type Proof struct {
	Code            string
	WebAuthnSession string
	WebAuthnAnswer  []byte
}

func requestGone() error {
	return apperr.NotFound("authorization request expired or already answered").I18n(apperr.CodeOAuthRequestGone, nil)
}

func (s *Service) pending(ctx context.Context, id string) (*database.OAuthAuthRequest, error) {
	r, err := s.repo.GetPendingOAuthAuthRequest(ctx, id, s.now())
	if errors.Is(err, sql.ErrNoRows) {
		return nil, requestGone()
	}
	return r, err
}

func (s *Service) account(ctx context.Context, username string) (*models.User, error) {
	u, err := s.repo.GetUserByUsername(ctx, username)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, apperr.Unauthorized("unauthorized")
	}
	return u, err
}

// Request describes a pending request to the account that opened it.
func (s *Service) Request(ctx context.Context, username, id string) (*models.OAuthConsentRequest, error) {
	r, err := s.pending(ctx, id)
	if err != nil {
		return nil, err
	}
	user, err := s.account(ctx, username)
	if err != nil {
		return nil, err
	}
	out := &models.OAuthConsentRequest{
		ID: r.ID, ClientName: r.ClientName, ClientID: r.ClientID, RedirectHost: redirectHost(r.RedirectURI),
		ClientHost: clientHost(r.ClientID), Loopback: isLocalApp(r.RedirectURI), ExpiresAt: r.ExpiresAt,
		Scope:   strings.Join(roleScopes(user.Role, strings.Fields(r.Scope)), " "),
		Allowed: user.CanAuthorizeMCP, MFA: s.factors.SecondFactors(ctx, user), HostNames: []string{},
	}
	ids, all, err := s.visibleHosts(ctx, user.Username, user.Role)
	if err != nil {
		return nil, err
	}
	out.AllHosts = all
	if !all {
		hosts, err := s.repo.GetAllHosts(ctx)
		if err != nil {
			return nil, err
		}
		for _, h := range hosts {
			if slices.Contains(ids, h.ID) {
				out.HostNames = append(out.HostNames, h.Name)
			}
		}
	}
	return out, nil
}

// clientHost is the site that publishes a client's description, and so vouches
// for its name. A client that registered itself has none.
func clientHost(id string) string {
	if strings.HasPrefix(id, registeredPrefix) {
		return ""
	}
	return redirectHost(id)
}

// visibleHosts applies the web interface's rule: an admin, or an account
// without host permissions, sees every host.
func (s *Service) visibleHosts(ctx context.Context, username, role string) (ids []string, all bool, err error) {
	if role == models.RoleAdmin {
		return nil, true, nil
	}
	perms, err := s.repo.ListUserHostPermissions(ctx, username)
	if err != nil {
		return nil, false, err
	}
	for _, p := range perms {
		ids = append(ids, p.HostID)
	}
	return ids, len(perms) == 0, nil
}

// Approve gives the client its code after a fresh second factor, with the
// accepted scopes only, and returns where to send the browser.
func (s *Service) Approve(ctx context.Context, by Actor, id string, accepted []string, proof Proof) (string, error) {
	ctx = WithIP(ctx, by.IP)
	r, err := s.pending(ctx, id)
	if err != nil {
		return "", err
	}
	user, err := s.account(ctx, by.Username)
	if err != nil {
		return "", err
	}
	details := auditDetails(r.ClientID, "redirect", redirectHost(r.RedirectURI))
	if err := s.mayAuthorize(ctx, user, "oauth_authorize", details); err != nil {
		return "", err
	}
	scope := grantedScopes(r.Scope, roleScopes(user.Role, accepted))
	if scope == "" {
		return "", apperr.Validation("at least one right must be accepted").I18n(apperr.CodeOAuthNoScope, nil)
	}
	if err := writeNeedsRead(strings.Fields(scope)); err != nil {
		return "", err
	}
	if err := s.verifyProof(ctx, by, proof, "oauth_authorize", details); err != nil {
		return "", err
	}

	now := s.now()
	code, stored := s.issue(codePrefix, now.Add(codeTTL))
	done, err := s.repo.DecideOAuthAuthRequest(ctx, r.ID, user.ID, scope, &stored, now)
	if err != nil {
		return "", err
	}
	if !done {
		return "", requestGone()
	}
	s.audit(ctx, by.Username, "oauth_authorize", auditDetails(r.ClientID, "redirect", redirectHost(r.RedirectURI), "scope", scope), "success")
	return s.answer(r, &op.CodeResponseType{Code: code, State: r.State})
}

// mayAuthorize holds what giving a right takes besides the second factor
// itself: the account's right to authorize, and a second factor to give.
func (s *Service) mayAuthorize(ctx context.Context, user *models.User, action, details string) error {
	if !user.CanAuthorizeMCP {
		s.audit(ctx, user.Username, action, details+" reason=no_right", "failed")
		return apperr.Forbidden("this account may not authorize a client").I18n(apperr.CodeOAuthNotAllowed, nil)
	}
	if f := s.factors.SecondFactors(ctx, user); !f.TOTP && !f.WebAuthn {
		s.audit(ctx, user.Username, action, details+" reason=no_second_factor", "failed")
		return apperr.Forbidden("a second factor is required").I18n(apperr.CodeOAuthMFARequired, nil)
	}
	return nil
}

func (s *Service) verifyProof(ctx context.Context, by Actor, proof Proof, action, details string) error {
	var err error
	if len(proof.WebAuthnAnswer) > 0 {
		err = s.factors.FinishSecondFactorWebAuthn(ctx, by.Username, proof.WebAuthnSession, proof.WebAuthnAnswer, by.IP, by.UserAgent)
	} else {
		err = s.factors.VerifySecondFactor(ctx, by.Username, proof.Code, by.IP, by.UserAgent)
	}
	if err != nil {
		s.audit(ctx, by.Username, action, details+" reason=second_factor", "failed")
	}
	return err
}

func writeNeedsRead(scopes []string) error {
	if slices.Contains(scopes, ScopeVulnWrite) && !slices.Contains(scopes, ScopeVulnRead) {
		return apperr.Validation("writing the security watch also requires reading it").I18n(apperr.CodeOAuthWriteNeedsRead, nil)
	}
	return nil
}

// Deny refuses a request and returns where to send the browser.
func (s *Service) Deny(ctx context.Context, by Actor, id string) (string, error) {
	ctx = WithIP(ctx, by.IP)
	r, err := s.pending(ctx, id)
	if err != nil {
		return "", err
	}
	user, err := s.account(ctx, by.Username)
	if err != nil {
		return "", err
	}
	done, err := s.repo.DecideOAuthAuthRequest(ctx, r.ID, user.ID, r.Scope, nil, s.now())
	if err != nil {
		return "", err
	}
	if !done {
		return "", requestGone()
	}
	s.audit(ctx, by.Username, "oauth_authorize_deny", auditDetails(r.ClientID), "success")
	denied := oidc.ErrAccessDenied().WithDescription("the user refused")
	denied.State = r.State
	return s.answer(r, denied)
}

func (s *Service) answer(r *database.OAuthAuthRequest, response any) (string, error) {
	return op.AuthResponseURLWithIssuer(r.RedirectURI, oidc.ResponseTypeCode, "", response, oidc.NewEncoder(), s.Issuer())
}

// --- Authorizations -------------------------------------------------------

// Access describes the MCP accesses. An admin sees every account's
// authorizations.
func (s *Service) Access(ctx context.Context, username string, admin bool) (*models.OAuthAccess, error) {
	user, err := s.account(ctx, username)
	if err != nil {
		return nil, err
	}
	filter := username
	if admin {
		filter = ""
	}
	grants, err := s.repo.ListActiveOAuthGrants(ctx, filter, s.now())
	if err != nil {
		return nil, err
	}
	for i := range grants {
		grants[i].Choices = choices(user, grants[i])
	}
	f := s.factors.SecondFactors(ctx, user)
	return &models.OAuthAccess{
		Enabled: true, ConnectorURL: s.Resource(), CanAuthorize: user.CanAuthorizeMCP,
		HasMFA: f.TOTP || f.WebAuthn, MFA: f, Grants: grants,
	}, nil
}

// choices are the rights an account may leave on an authorization. Only its
// holder, with the right to authorize, may be offered one it does not have.
func choices(viewer *models.User, g models.OAuthGrant) []string {
	offered := Scopes()
	if g.Username != viewer.Username || !viewer.CanAuthorizeMCP {
		offered = keepScopes(offered, strings.Fields(g.Scope))
	}
	return append([]string{}, roleScopes(g.HolderRole, offered)...)
}

// RightsChange asks for the rights an authorization must be left with.
type RightsChange struct {
	Scopes []string
	// SeenScope is the scope of the authorization as it was shown.
	SeenScope string
	Proof     Proof
}

func grantNotFound() error {
	return apperr.NotFound("authorization not found").I18n(apperr.CodeOAuthGrantNotFound, nil)
}

func rightsChanged() error {
	return apperr.Conflict("the rights of this access changed meanwhile").I18n(apperr.CodeOAuthRightsChanged, nil)
}

// SetRights changes the rights of a live authorization, which takes effect on
// the next call of its tokens. Its holder adds and removes; an admin only
// removes from another account's. Adding takes what the consent takes.
func (s *Service) SetRights(ctx context.Context, by Actor, admin bool, id string, change RightsChange) error {
	ctx = WithIP(ctx, by.IP)
	filter := by.Username
	if admin {
		filter = ""
	}
	grants, err := s.repo.ListActiveOAuthGrants(ctx, filter, s.now())
	if err != nil {
		return err
	}
	i := slices.IndexFunc(grants, func(g models.OAuthGrant) bool { return g.ID == id })
	if i < 0 {
		return grantNotFound()
	}
	g := grants[i]
	if g.Scope != change.SeenScope {
		return rightsChanged()
	}
	allowed := roleScopes(g.HolderRole, Scopes())
	for _, scope := range change.Scopes {
		if !slices.Contains(allowed, scope) {
			return apperr.Validation("this right cannot be given to this account").I18n(apperr.CodeOAuthScopeNotAllowed, nil)
		}
	}
	wanted := keepScopes(Scopes(), change.Scopes)
	if len(wanted) == 0 {
		return apperr.Validation("at least one right must stay: remove the access to remove them all").I18n(apperr.CodeOAuthKeepOneRight, nil)
	}
	if err := writeNeedsRead(wanted); err != nil {
		return err
	}
	held := strings.Fields(g.Scope)
	added := slices.DeleteFunc(slices.Clone(wanted), func(s string) bool { return slices.Contains(held, s) })
	removed := slices.DeleteFunc(keepScopes(Scopes(), held), func(s string) bool { return slices.Contains(wanted, s) })
	if len(added)+len(removed) == 0 {
		return nil
	}
	details := auditDetails(g.ClientID, "application", g.ClientName, "grant", g.ID, "account", g.Username,
		"added", strings.Join(added, " "), "removed", strings.Join(removed, " "))
	if len(added) > 0 {
		if g.Username != by.Username {
			s.audit(ctx, by.Username, "oauth_grant_rights", details+" reason=not_holder", "failed")
			return apperr.Forbidden("only the account that gave this access can add a right").I18n(apperr.CodeOAuthAddByHolder, nil)
		}
		user, err := s.account(ctx, by.Username)
		if err != nil {
			return err
		}
		if err := s.mayAuthorize(ctx, user, "oauth_grant_rights", details); err != nil {
			return err
		}
		if err := s.verifyProof(ctx, by, change.Proof, "oauth_grant_rights", details); err != nil {
			return err
		}
	}
	// What is not a right, such as offline_access, stays as it was.
	for _, token := range held {
		if !slices.Contains(Scopes(), token) {
			wanted = append(wanted, token)
		}
	}
	err = s.repo.UpdateOAuthGrantScope(ctx, database.OAuthScopeChange{
		ID: g.ID, Seen: change.SeenScope, Scope: strings.Join(wanted, " "),
		Actor: by.Username, IP: by.IP, Details: details, Now: s.now(),
	})
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return grantNotFound()
	case errors.Is(err, database.ErrOAuthScopeChanged):
		return rightsChanged()
	}
	return err
}

// Revoke ends an authorization at once: its own for an account, any for an
// admin.
func (s *Service) Revoke(ctx context.Context, by Actor, admin bool, id string) error {
	ctx = WithIP(ctx, by.IP)
	filter := by.Username
	if admin {
		filter = ""
	}
	owner, err := s.repo.RevokeOAuthGrant(ctx, id, filter, database.OAuthRevokedByUser, s.now())
	if errors.Is(err, sql.ErrNoRows) {
		return grantNotFound()
	}
	if err != nil {
		return err
	}
	s.audit(ctx, by.Username, "oauth_grant_revoke", fmt.Sprintf("grant=%s account=%q", id, owner), "success")
	return nil
}

// Maintain reports the authorizations about to end and deletes old rows.
func (s *Service) Maintain(ctx context.Context) error {
	now := s.now()
	grants, err := s.repo.ClaimExpiringOAuthGrants(ctx, now.Add(expiryNotice), now)
	if err != nil {
		return err
	}
	for _, g := range grants {
		s.notify.Expiring(ctx, g.Username, g.ClientName, g.ExpiresAt)
	}
	return s.repo.CleanOAuth(ctx, now)
}

// --- Resource side --------------------------------------------------------

var (
	// ErrTokenInvalid is an access token that opens nothing (401).
	ErrTokenInvalid = errors.New("invalid access token")
	// ErrInsufficientScope is a valid token without the needed right (403).
	ErrInsufficientScope = errors.New("insufficient scope")
)

// Principal is the account an access token stands for, with its rights as they
// are now.
type Principal struct {
	GrantID, Username string
	ClientName        string
	AllHosts          bool
	HostIDs           []string
	Scopes            []string
	ExpiresAt         time.Time
}

// Authenticate checks an access token presented to the MCP endpoint. Any other
// kind of token fails on its shape, before the database is read.
func (s *Service) Authenticate(ctx context.Context, token, ip string) (*Principal, error) {
	lookup, ok := opaquetoken.Parse(AccessPrefix, token)
	if !ok {
		return nil, ErrTokenInvalid
	}
	now := s.now()
	a, err := s.repo.GetOAuthAccessToken(ctx, lookup, now)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrTokenInvalid
	}
	if err != nil {
		return nil, err
	}
	if !s.matcher(token)(a.Hash) || a.Resource != s.Resource() || !s.clients.isAllowed(a.ClientID) {
		return nil, ErrTokenInvalid
	}
	scopes := roleScopes(a.Role, keepScopes(Scopes(), strings.Fields(a.Scope)))
	if len(scopes) == 0 {
		return nil, ErrInsufficientScope
	}
	ids, all, err := s.visibleHosts(ctx, a.Username, a.Role)
	if err != nil {
		return nil, err
	}
	if err := s.repo.TouchOAuthGrant(ctx, a.ID, ip, now); err != nil {
		slog.WarnContext(ctx, "oauth last use not recorded", slog.Any("err", err))
	}
	return &Principal{GrantID: a.ID, ClientName: a.ClientName, Username: a.Username, AllHosts: all, HostIDs: ids, Scopes: scopes, ExpiresAt: a.TokenExpiresAt}, nil
}

// --- Request context ------------------------------------------------------

type ipKey struct{}

// WithIP carries the caller's address to the audit log.
func WithIP(ctx context.Context, ip string) context.Context {
	return context.WithValue(ctx, ipKey{}, ip)
}

func ipFrom(ctx context.Context) string {
	ip, _ := ctx.Value(ipKey{}).(string)
	return ip
}

// auditDetails formats an entry. Values that a caller chose are quoted and cut.
func auditDetails(clientID string, pairs ...string) string {
	if len(clientID) > 200 {
		clientID = clientID[:200]
	}
	out := fmt.Sprintf("client=%q", clientID)
	for i := 0; i+1 < len(pairs); i += 2 {
		out += fmt.Sprintf(" %s=%q", pairs[i], pairs[i+1])
	}
	return out
}

func newGrantID() string { return uuid.NewString() }

func grantExpiry(now time.Time) time.Time { return now.AddDate(1, 0, 0) }

func newRequestID() string {
	token, _ := opaquetoken.Generate("")
	return token
}

// unauthorizedClient is a client error answered with 401 rather than 400.
func unauthorizedClient(msg string) error {
	return op.NewStatusError(oidc.ErrInvalidClient().WithDescription("%s", msg), http.StatusUnauthorized)
}
