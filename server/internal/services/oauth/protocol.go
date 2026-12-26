package oauth

import (
	"context"
	"encoding/base64"
	"errors"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/zitadel/oidc/v3/pkg/oidc"
	"github.com/zitadel/oidc/v3/pkg/op"

	"github.com/serversupervisor/server/internal/database"
	"github.com/serversupervisor/server/internal/logging"
	"github.com/serversupervisor/server/internal/opaquetoken"
)

// scopeOffline is accepted from clients that ask for it. Refresh tokens are
// issued either way.
const scopeOffline = "offline_access"

// Metadata describes this authorization server (RFC 8414).
func (s *Service) Metadata() any {
	iss, register := s.Issuer(), ""
	if s.clients.open() {
		register = iss + RegistrationPath
	}
	return struct {
		Issuer                string   `json:"issuer"`
		AuthorizationEndpoint string   `json:"authorization_endpoint"`
		TokenEndpoint         string   `json:"token_endpoint"`
		RegistrationEndpoint  string   `json:"registration_endpoint,omitempty"`
		ScopesSupported       []string `json:"scopes_supported"`
		ResponseTypes         []string `json:"response_types_supported"`
		ResponseModes         []string `json:"response_modes_supported"`
		GrantTypes            []string `json:"grant_types_supported"`
		AuthMethods           []string `json:"token_endpoint_auth_methods_supported"`
		CodeChallengeMethods  []string `json:"code_challenge_methods_supported"`
		IssParameter          bool     `json:"authorization_response_iss_parameter_supported"`
		ClientIDMetadata      bool     `json:"client_id_metadata_document_supported"`
	}{
		iss, iss + AuthorizePath, iss + TokenPath, register,
		[]string{ScopeRead, scopeOffline},
		[]string{"code"},
		[]string{"query"},
		[]string{"authorization_code", "refresh_token"},
		[]string{"none"},
		[]string{"S256"},
		true, true,
	}
}

// ResourceMetadata describes the MCP endpoint (RFC 9728).
func (s *Service) ResourceMetadata() any {
	return struct {
		Resource             string   `json:"resource"`
		ResourceName         string   `json:"resource_name"`
		AuthorizationServers []string `json:"authorization_servers"`
		ScopesSupported      []string `json:"scopes_supported"`
		BearerMethods        []string `json:"bearer_methods_supported"`
	}{s.Resource(), "ServerSupervisor", []string{s.Issuer()}, []string{ScopeRead}, []string{"header"}}
}

// Handler serves the authorization and token endpoints. The library decodes and
// orders the checks; strictRequest refuses first what it would let through.
func (s *Service) Handler() http.Handler {
	h := op.RegisterServer(&protocolServer{s: s}, op.Endpoints{
		Authorization: op.NewEndpoint(AuthorizePath),
		Token:         op.NewEndpoint(TokenPath),
	}, op.WithServerCORSOptions(nil))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Pragma", "no-cache")
		if err := strictRequest(r); err != nil {
			op.WriteError(w, r, err, nil)
			return
		}
		if s.clients.open() {
			w = &noForeignRedirect{ResponseWriter: w, consent: s.Issuer() + ConsentPath}
		}
		h.ServeHTTP(w, r.WithContext(op.ContextWithIssuer(r.Context(), s.Issuer())))
	})
}

// strictRequest enforces the method, the content type and single-valued
// parameters. Parameters of a token request only count in its body: in the
// address they would end up in logs.
func strictRequest(r *http.Request) error {
	bad := func(msg string) error { return oidc.ErrInvalidRequest().WithDescription("%s", msg) }
	var params url.Values
	if r.URL.Path == TokenPath {
		if r.Method != http.MethodPost {
			return op.NewStatusError(bad("method not allowed"), http.StatusMethodNotAllowed)
		}
		if ct, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || ct != "application/x-www-form-urlencoded" {
			return bad("content type must be application/x-www-form-urlencoded")
		}
		if r.URL.RawQuery != "" {
			return bad("parameters must be in the request body")
		}
		if err := r.ParseForm(); err != nil {
			return bad("malformed form")
		}
		params = r.PostForm
	} else {
		if r.Method != http.MethodGet {
			return op.NewStatusError(bad("method not allowed"), http.StatusMethodNotAllowed)
		}
		q, err := url.ParseQuery(r.URL.RawQuery)
		if err != nil || len(r.URL.RawQuery) > 8<<10 {
			return bad("malformed query")
		}
		params = q
	}
	for name, values := range params {
		if len(values) > 1 {
			return bad("parameter given more than once: " + strings.ToValidUTF8(name[:min(len(name), 40)], ""))
		}
	}
	return nil
}

// protocolServer answers the library. Every method it does not define is
// refused by op.UnimplementedServer.
type protocolServer struct {
	op.UnimplementedServer
	s *Service
}

// AuthorizationResponseIssParameterSupported adds iss to error redirects too
// (RFC 9207).
func (p *protocolServer) AuthorizationResponseIssParameterSupported() bool { return true }

// VerifyAuthRequest identifies the client and its redirect URI. A failure here
// is shown to the user and never redirected.
func (p *protocolServer) VerifyAuthRequest(ctx context.Context, r *op.Request[oidc.AuthRequest]) (*op.ClientRequest[oidc.AuthRequest], error) {
	refuse := func(err error, reason string) (*op.ClientRequest[oidc.AuthRequest], error) {
		p.s.audit(ctx, "", "oauth_authorize", auditDetails(r.Data.ClientID, "reason", reason), "failed")
		return nil, err
	}
	c, err := p.s.client(ctx, r.Data.ClientID)
	switch {
	case errors.Is(err, errClientNotAllowed):
		return refuse(unauthorizedClient("this client is not accepted"), "client_not_allowed")
	case errors.Is(err, errClientUnknown):
		return refuse(unauthorizedClient("this client is not registered: remove the connection in the application and add it again"), "client_unknown")
	}
	if err != nil {
		slog.WarnContext(ctx, "oauth client document refused",
			slog.String("client_id", logging.Sanitize(r.Data.ClientID)), slog.String("err", logging.Sanitize(err.Error())))
		return refuse(unauthorizedClient("the client's description could not be verified"), "client_document")
	}
	if !c.allowsRedirect(r.Data.RedirectURI) {
		return refuse(oidc.ErrInvalidRequestRedirectURI().WithDescription("redirect_uri is not registered for this client"), "redirect_uri")
	}

	// Unknown scopes are ignored (RFC 6749 section 3.3); a request that names
	// some but not ours is left empty, which the library refuses.
	asked := r.Data.Scopes
	r.Data.Scopes = nil
	if len(asked) == 0 || slices.Contains(asked, ScopeRead) {
		r.Data.Scopes = append(r.Data.Scopes, ScopeRead)
		if slices.Contains(asked, scopeOffline) {
			r.Data.Scopes = append(r.Data.Scopes, scopeOffline)
		}
	}
	return &op.ClientRequest[oidc.AuthRequest]{Request: r, Client: c}, nil
}

// Authorize records the request and sends the browser to the consent page.
func (p *protocolServer) Authorize(ctx context.Context, r *op.ClientRequest[oidc.AuthRequest]) (*op.Redirect, error) {
	d := r.Data
	switch {
	// A client that names no audience gets the only one there is.
	case r.Form.Has("resource") && r.Form.Get("resource") != p.s.Resource():
		return nil, oidc.ErrInvalidTarget().WithDescription("resource must be %s", p.s.Resource())
	case d.CodeChallengeMethod != oidc.CodeChallengeMethodS256 || !validChallenge(d.CodeChallenge):
		return nil, oidc.ErrInvalidRequest().WithDescription("PKCE with S256 is required")
	case r.Form.Has("request") || r.Form.Has("request_uri"):
		return nil, oidc.ErrRequestNotSupported()
	case d.ResponseMode != "" && d.ResponseMode != oidc.ResponseModeQuery:
		return nil, oidc.ErrInvalidRequest().WithDescription("unsupported response_mode")
	case slices.Contains(d.Prompt, oidc.PromptNone):
		return nil, oidc.ErrInteractionRequired().WithDescription("consent is always asked")
	case len(d.State) > 2048:
		return nil, op.NewStatusError(oidc.ErrInvalidRequest().WithDescription("state is too long"), http.StatusBadRequest)
	}
	now := p.s.now()
	req := database.OAuthAuthRequest{
		ID: newRequestID(), ClientID: d.ClientID, ClientName: r.Client.(*client).name, RedirectURI: d.RedirectURI,
		State: d.State, CodeChallenge: d.CodeChallenge, Scope: strings.Join(d.Scopes, " "), Resource: p.s.Resource(),
		CreatedAt: now, ExpiresAt: now.Add(requestTTL),
	}
	if err := p.s.repo.CreateOAuthAuthRequest(ctx, req); err != nil {
		return nil, internal(ctx, err)
	}
	return op.NewRedirect(p.s.Issuer() + ConsentPath + "?request=" + url.QueryEscape(req.ID)), nil
}

// validChallenge accepts the base64url form of a SHA-256.
func validChallenge(c string) bool {
	raw, err := base64.RawURLEncoding.Strict().DecodeString(c)
	return err == nil && len(raw) == 32
}

// VerifyClient accepts public clients. It reads no document: the code or
// refresh token names the client it was issued to. A registration that no longer
// exists is an invalid client, which tells the client to register again.
func (p *protocolServer) VerifyClient(ctx context.Context, r *op.Request[op.ClientCredentials]) (op.Client, error) {
	if !p.s.clients.isAllowed(r.Data.ClientID) || r.Data.ClientSecret != "" || r.Data.ClientAssertion != "" {
		p.s.audit(ctx, "", "oauth_token", auditDetails(r.Data.ClientID, "reason", "client"), "failed")
		return nil, unauthorizedClient("this client is not accepted")
	}
	if strings.HasPrefix(r.Data.ClientID, registeredPrefix) {
		if _, err := p.s.client(ctx, r.Data.ClientID); errors.Is(err, errClientUnknown) {
			return nil, unauthorizedClient("this client is not registered")
		} else if err != nil {
			return nil, internal(ctx, err)
		}
	}
	return &client{id: r.Data.ClientID}, nil
}

func (p *protocolServer) CodeExchange(ctx context.Context, r *op.ClientRequest[oidc.AccessTokenRequest]) (*op.Response, error) {
	clientID := r.Client.GetID()
	lookup, ok := opaquetoken.Parse(codePrefix, r.Data.Code)
	if !ok {
		return nil, p.refuseToken(ctx, clientID, "code", nil, database.ErrOAuthInvalid)
	}
	now := p.s.now()
	expires := grantExpiry(now)
	access, refresh, stored := p.s.issuePair(expires)
	g, err := p.s.repo.RedeemOAuthCode(ctx, database.OAuthCodeRedemption{
		Prefix:  lookup,
		Matches: p.s.matcher(r.Data.Code),
		Check: func(req database.OAuthAuthRequest) error {
			v := r.Data.CodeVerifier
			pkce := len(v) >= 43 && len(v) <= 128 &&
				oidc.VerifyCodeChallenge(&oidc.CodeChallenge{Challenge: req.CodeChallenge, Method: oidc.CodeChallengeMethodS256}, v)
			if !pkce || req.ClientID != clientID || req.RedirectURI != r.Data.RedirectURI {
				return database.ErrOAuthInvalid
			}
			return p.checkResource(r.Form, req.Resource)
		},
		GrantID: newGrantID(), GrantExpiresAt: expires, RedirectHost: redirectHost, Tokens: stored, Now: now,
	})
	if err != nil {
		return nil, p.refuseToken(ctx, clientID, "code", g, err)
	}
	p.s.audit(ctx, g.Username, "oauth_token", auditDetails(clientID, "grant", g.ID), "success")
	return tokenResponse(access, refresh, g.Scope), nil
}

func (p *protocolServer) RefreshToken(ctx context.Context, r *op.ClientRequest[oidc.RefreshTokenRequest]) (*op.Response, error) {
	clientID := r.Client.GetID()
	lookup, ok := opaquetoken.Parse(refreshPrefix, r.Data.RefreshToken)
	if !ok {
		return nil, p.refuseToken(ctx, clientID, "refresh", nil, database.ErrOAuthInvalid)
	}
	var access, refresh string
	g, err := p.s.repo.RotateOAuthRefreshToken(ctx, database.OAuthRotation{
		Prefix:  lookup,
		Matches: p.s.matcher(r.Data.RefreshToken),
		Check: func(g database.OAuthGrantRecord) error {
			if g.ClientID != clientID {
				return database.ErrOAuthInvalid
			}
			for _, scope := range r.Data.Scopes {
				if !slices.Contains(strings.Fields(g.Scope), scope) {
					return oidc.ErrInvalidScope().WithDescription("scope exceeds what was authorized")
				}
			}
			return p.checkResource(r.Form, g.Resource)
		},
		Tokens: func(g database.OAuthGrantRecord) (stored database.OAuthTokens) {
			access, refresh, stored = p.s.issuePair(g.ExpiresAt)
			return stored
		},
		Grace: refreshGrace, Now: p.s.now(),
	})
	if err != nil {
		return nil, p.refuseToken(ctx, clientID, "refresh", g, err)
	}
	p.s.audit(ctx, g.Username, "oauth_token_refresh", auditDetails(clientID, "grant", g.ID), "success")
	return tokenResponse(access, refresh, g.Scope), nil
}

// checkResource applies RFC 8707: when the client names an audience, it must be
// the one that was authorized, and still this server's.
func (p *protocolServer) checkResource(form url.Values, granted string) error {
	if granted != p.s.Resource() || (form.Has("resource") && form.Get("resource") != granted) {
		return oidc.ErrInvalidTarget().WithDescription("resource must be %s", p.s.Resource())
	}
	return nil
}

// refuseToken audits a refusal and turns it into a protocol error. The client
// is not told why its code or token is refused.
func (p *protocolServer) refuseToken(ctx context.Context, clientID, kind string, g *database.OAuthGrantRecord, err error) error {
	var protocol *oidc.Error
	switch {
	case errors.Is(err, database.ErrOAuthReuse) && g != nil:
		p.s.audit(ctx, g.Username, "oauth_token_reuse", auditDetails(clientID, "kind", kind, "grant", g.ID), "failed")
		p.s.notify.TokenReused(context.WithoutCancel(ctx), g.Username, g.ClientName)
	case errors.Is(err, database.ErrOAuthInvalid), errors.As(err, &protocol):
		p.s.audit(ctx, "", "oauth_token", auditDetails(clientID, "kind", kind, "reason", "refused"), "failed")
	default:
		return internal(ctx, err)
	}
	if protocol != nil {
		return protocol
	}
	return oidc.ErrInvalidGrant().WithDescription("the code or token is not valid")
}

func internal(ctx context.Context, err error) error {
	slog.ErrorContext(ctx, "oauth request failed", slog.Any("err", err))
	return op.NewStatusError(oidc.ErrServerError().WithDescription("internal error"), http.StatusInternalServerError)
}

func tokenResponse(access, refresh, scope string) *op.Response {
	return op.NewResponse(&oidc.AccessTokenResponse{
		AccessToken:  access,
		TokenType:    oidc.BearerToken,
		RefreshToken: refresh,
		ExpiresIn:    uint64(accessTTL.Seconds()),
		Scope:        strings.Fields(scope),
	})
}
