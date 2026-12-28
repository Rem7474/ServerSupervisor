package oauth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/zitadel/oidc/v3/pkg/oidc"
	"github.com/zitadel/oidc/v3/pkg/op"
)

const (
	clientFetchTimeout = 5 * time.Second
	clientMaxBytes     = 64 << 10
	clientMinCache     = 5 * time.Minute
	clientMaxCache     = 24 * time.Hour
	clientCacheSize    = 256
)

var (
	errClientNotAllowed = errors.New("client_id is not on the list of accepted clients")
	errPrivateAddress   = errors.New("client document address is not public")
)

// client is an MCP client, as described by its metadata document or by its
// registration. It implements op.Client for a public client: no secret, code and refresh only.
type client struct {
	id        string
	name      string
	redirects []string
}

func (c *client) GetID() string                    { return c.id }
func (c *client) RedirectURIs() []string           { return c.redirects }
func (c *client) PostLogoutRedirectURIs() []string { return nil }
func (c *client) AuthMethod() oidc.AuthMethod      { return oidc.AuthMethodNone }
func (c *client) ResponseTypes() []oidc.ResponseType {
	return []oidc.ResponseType{oidc.ResponseTypeCode}
}
func (c *client) GrantTypes() []oidc.GrantType {
	return []oidc.GrantType{oidc.GrantTypeCode, oidc.GrantTypeRefreshToken}
}
func (c *client) LoginURL(string) string                                       { return "" }
func (c *client) AccessTokenType() op.AccessTokenType                          { return op.AccessTokenTypeBearer }
func (c *client) IDTokenLifetime() time.Duration                               { return 0 }
func (c *client) DevMode() bool                                                { return false }
func (c *client) RestrictAdditionalIdTokenScopes() func([]string) []string     { return noScopes }
func (c *client) RestrictAdditionalAccessTokenScopes() func([]string) []string { return noScopes }
func (c *client) IsScopeAllowed(scope string) bool                             { return slices.Contains(Scopes(), scope) }
func (c *client) IDTokenUserinfoClaimsAssertion() bool                         { return false }
func (c *client) ClockSkew() time.Duration                                     { return 0 }

func (c *client) ApplicationType() op.ApplicationType {
	if slices.ContainsFunc(c.redirects, isLocalApp) {
		return op.ApplicationTypeNative
	}
	return op.ApplicationTypeWeb
}

func noScopes([]string) []string { return nil }

// allowsRedirect compares a redirect URI with the registered ones: exactly, or
// for a loopback URI, everything but the port (RFC 8252 section 7.3).
func (c *client) allowsRedirect(uri string) bool {
	if slices.Contains(c.redirects, uri) {
		return true
	}
	got, err := url.Parse(uri)
	if err != nil || !isLoopbackURI(uri) {
		return false
	}
	if port := got.Port(); port != "" {
		if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 {
			return false
		}
	}
	for _, registered := range c.redirects {
		want, err := url.Parse(registered)
		if err != nil || !isLoopbackURI(registered) {
			continue
		}
		// Rebuilding the registered URI with the requested port leaves no room
		// for a difference in case, escaping, user info, query or fragment.
		want.Host = want.Hostname()
		if port := got.Port(); port != "" {
			want.Host = net.JoinHostPort(want.Hostname(), port)
		}
		if want.String() == uri {
			return true
		}
	}
	return false
}

func isLoopbackURI(uri string) bool {
	u, err := url.Parse(uri)
	return err == nil && u.Scheme == "http" && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1")
}

// isLocalApp reports whether a redirect URI reaches a program on the user's own
// computer: a loopback address, or the private scheme of an application.
func isLocalApp(uri string) bool {
	u, err := url.Parse(uri)
	return err == nil && u.Scheme != "https"
}

// redirectHost names where an answer goes, as shown to the user: the host, with
// the scheme when it is an application's own.
func redirectHost(uri string) string {
	u, err := url.Parse(uri)
	switch {
	case err != nil:
		return ""
	case u.Scheme == "http" || u.Scheme == "https":
		return u.Host
	case u.Host == "":
		return u.Scheme + ":"
	}
	return u.Scheme + "://" + u.Host
}

// clientStore resolves a client_id to its metadata document (Client ID Metadata
// Document). When client_ids are configured, only those are ever fetched;
// otherwise any public https address is.
type clientStore struct {
	allowed []string
	http    *http.Client
	now     func() time.Time

	mu    sync.Mutex
	cache map[string]cachedClient
}

type cachedClient struct {
	client  *client
	expires time.Time
}

func newClientStore(allowed []string) *clientStore {
	dialer := &net.Dialer{Timeout: clientFetchTimeout, Control: refusePrivateAddress}
	return &clientStore{
		allowed: allowed,
		now:     time.Now,
		cache:   map[string]cachedClient{},
		http: &http.Client{
			Timeout: clientFetchTimeout,
			// No proxy: it would resolve the address in our place, past the check.
			Transport: &http.Transport{
				Proxy:               nil,
				DialContext:         dialer.DialContext,
				TLSHandshakeTimeout: clientFetchTimeout,
				ForceAttemptHTTP2:   true,
				MaxIdleConns:        2,
				IdleConnTimeout:     30 * time.Second,
			},
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

// open reports whether any client is accepted.
func (s *clientStore) open() bool { return len(s.allowed) == 0 }

func (s *clientStore) isAllowed(id string) bool { return s.open() || slices.Contains(s.allowed, id) }

// get returns the client, from the cache or from its document.
func (s *clientStore) get(ctx context.Context, id string) (*client, error) {
	if !s.isAllowed(id) {
		return nil, errClientNotAllowed
	}
	s.mu.Lock()
	hit, ok := s.cache[id]
	s.mu.Unlock()
	if ok && hit.expires.After(s.now()) {
		return hit.client, nil
	}
	c, ttl, err := s.fetch(ctx, id)
	if err != nil {
		return nil, err
	}
	s.store(id, cachedClient{client: c, expires: s.now().Add(ttl)})
	return c, nil
}

// store keeps the cache bounded: callers choose the client_ids.
func (s *clientStore) store(id string, c cachedClient) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.cache) >= clientCacheSize {
		maps.DeleteFunc(s.cache, func(_ string, c cachedClient) bool { return !c.expires.After(s.now()) })
	}
	for k := range s.cache {
		if len(s.cache) < clientCacheSize {
			break
		}
		delete(s.cache, k)
	}
	s.cache[id] = c
}

func (s *clientStore) fetch(ctx context.Context, id string) (*client, time.Duration, error) {
	if err := ValidateClientID(id); err != nil {
		return nil, 0, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, id, nil)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "ServerSupervisor")
	resp, err := s.http.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("client document: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, 0, fmt.Errorf("client document: status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, clientMaxBytes+1))
	if err != nil {
		return nil, 0, fmt.Errorf("client document: %w", err)
	}
	if len(body) > clientMaxBytes {
		return nil, 0, errors.New("client document: too large")
	}
	c, err := parseClient(id, body)
	if err != nil {
		return nil, 0, err
	}
	return c, cacheTTL(resp.Header.Get("Cache-Control")), nil
}

// parseClient validates a metadata document. Redirect URIs are limited to the
// site that publishes it and to the user's own computer.
func parseClient(id string, body []byte) (*client, error) {
	var doc struct {
		ClientID     string   `json:"client_id"`
		ClientName   string   `json:"client_name"`
		RedirectURIs []string `json:"redirect_uris"`
		GrantTypes   []string `json:"grant_types"`
		AuthMethod   string   `json:"token_endpoint_auth_method"`
	}
	if err := json.Unmarshal(body, &doc); err != nil {
		return nil, fmt.Errorf("client document: %w", err)
	}
	if doc.ClientID != id {
		return nil, errors.New("client document: client_id does not match its address")
	}
	if doc.AuthMethod != string(oidc.AuthMethodNone) {
		return nil, errors.New("client document: unsupported token_endpoint_auth_method")
	}
	if len(doc.GrantTypes) > 0 && !slices.Contains(doc.GrantTypes, string(oidc.GrantTypeCode)) {
		return nil, errors.New("client document: authorization_code grant missing")
	}
	self, _ := url.Parse(id)
	c := &client{id: id, name: displayName(doc.ClientName, self.Host)}
	for _, uri := range doc.RedirectURIs {
		u, err := url.Parse(uri)
		if err != nil || u.User != nil || u.Fragment != "" || len(uri) > maxRedirectURILen {
			continue
		}
		if isLoopbackURI(uri) || (u.Scheme == "https" && u.Host == self.Host) {
			c.redirects = append(c.redirects, uri)
		}
	}
	if len(c.redirects) == 0 {
		return nil, errors.New("client document: no acceptable redirect_uri")
	}
	return c, nil
}

// cacheTTL follows the document's max-age, within bounds: never so short that
// each request triggers a fetch, never so long that a change is missed.
func cacheTTL(header string) time.Duration {
	for _, part := range strings.Split(header, ",") {
		if v, ok := strings.CutPrefix(strings.TrimSpace(strings.ToLower(part)), "max-age="); ok {
			if n, err := strconv.Atoi(v); err == nil && n > 0 && n < int(clientMaxCache/time.Second) {
				return max(time.Duration(n)*time.Second, clientMinCache)
			} else if err == nil && n > 0 {
				return clientMaxCache
			}
		}
	}
	return clientMinCache
}

// ValidateClientID checks that a client_id can be a metadata document address.
func ValidateClientID(id string) error {
	u, err := url.Parse(id)
	switch {
	case err != nil:
		return fmt.Errorf("client_id: %w", err)
	case u.Scheme != "https" || u.Host == "":
		return errors.New("client_id must be an https address")
	case u.User != nil || u.Fragment != "" || u.RawQuery != "":
		return errors.New("client_id must not carry user info, a query or a fragment")
	case u.Path == "" || u.Path == "/":
		return errors.New("client_id must have a path")
	case len(id) > 512:
		return errors.New("client_id is too long")
	}
	for _, seg := range strings.Split(u.Path, "/") {
		if seg == "." || seg == ".." {
			return errors.New("client_id must not contain dot segments")
		}
	}
	return nil
}

// refusePrivateAddress runs on the address actually dialed, after DNS
// resolution, so a name pointing inside the network is refused too.
func refusePrivateAddress(_, address string, _ syscall.RawConn) error {
	ap, err := netip.ParseAddrPort(address)
	if err != nil || !publicAddr(ap.Addr()) {
		return errPrivateAddress
	}
	return nil
}

var nonPublicPrefixes = func() []netip.Prefix {
	var out []netip.Prefix
	for _, p := range []string{
		"0.0.0.0/8", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8", "169.254.0.0/16", "172.16.0.0/12",
		"192.0.0.0/24", "192.0.2.0/24", "192.88.99.0/24", "192.168.0.0/16", "198.18.0.0/15",
		"198.51.100.0/24", "203.0.113.0/24", "224.0.0.0/3",
		// Inside 2000::/3: special-purpose, documentation and 6to4 (which embeds
		// an IPv4 address).
		"2001::/23", "2001:db8::/32", "2002::/16", "3fff::/20",
	} {
		out = append(out, netip.MustParsePrefix(p))
	}
	return out
}()

var globalUnicast6 = netip.MustParsePrefix("2000::/3")

func publicAddr(a netip.Addr) bool {
	a = a.Unmap()
	if !a.IsValid() || a.Zone() != "" || (a.Is6() && !globalUnicast6.Contains(a)) {
		return false
	}
	return !slices.ContainsFunc(nonPublicPrefixes, func(p netip.Prefix) bool { return p.Contains(a) })
}
