package registry

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const (
	userAgent    = "ServerSupervisor/1.0"
	maxBody      = 8 << 20
	maxRedirects = 5
	// manifestAccept lists the four manifest kinds. The digest a registry
	// answers depends on it, and stored digests were read with these four.
	manifestAccept = "application/vnd.docker.distribution.manifest.v2+json, " +
		"application/vnd.docker.distribution.manifest.list.v2+json, " +
		"application/vnd.oci.image.manifest.v1+json, " +
		"application/vnd.oci.image.index.v1+json"
)

// Credentials authenticate against the one registry they were chosen for.
// Token is the server's GitHub token and is only ever sent to ghcr.io.
type Credentials struct {
	Token    string
	Username string
	Password string
}

func (c Credentials) hasBasic() bool { return c.Username != "" && c.Password != "" }

// Client talks to registries over https.
type Client struct {
	http *http.Client

	mu     sync.Mutex
	tokens map[string]cachedToken
}

type cachedToken struct {
	value   string
	expires time.Time
}

// New returns a client using base's transport and timeout; nil means the
// default transport and a 20 s timeout.
func New(base *http.Client) *Client {
	hc := &http.Client{Timeout: 20 * time.Second}
	if base != nil {
		hc.Transport = base.Transport
		if base.Timeout > 0 {
			hc.Timeout = base.Timeout
		}
	}
	hc.CheckRedirect = checkRedirect
	return &Client{http: hc, tokens: map[string]cachedToken{}}
}

// checkRedirect keeps credentials on the host they were sent to. The standard
// client also forwards them to subdomains.
func checkRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= maxRedirects {
		return errors.New("too many redirects")
	}
	if req.URL.Scheme != "https" {
		return errors.New("redirect to a non https address refused")
	}
	if req.URL.Host != via[0].URL.Host {
		req.Header.Del("Authorization")
	}
	return nil
}

type response struct {
	status int
	header http.Header
	body   []byte
}

func (c *Client) send(ctx context.Context, method, target, accept, authorization string) (response, error) {
	req, err := http.NewRequestWithContext(ctx, method, target, nil)
	if err != nil {
		return response{}, unavailable("%v", err)
	}
	if req.URL.Scheme != "https" {
		return response{}, unavailable("non https address refused")
	}
	req.Header.Set("User-Agent", userAgent)
	if accept != "" {
		req.Header.Set("Accept", accept)
	}
	if authorization != "" {
		req.Header.Set("Authorization", authorization)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return response{}, unavailable("%v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil {
		return response{}, unavailable("%v", err)
	}
	if len(body) > maxBody {
		return response{}, unavailable("answer of %s is too large", req.URL.Host)
	}
	return response{status: resp.StatusCode, header: resp.Header, body: body}, nil
}

// request performs one registry API call, answering the authentication
// challenge of the registry when there is one.
func (c *Client) request(ctx context.Context, ref Ref, creds Credentials, method, target, accept string) (response, error) {
	key := tokenKey(ref, creds)
	authorization := ""
	if token := c.cached(key); token != "" {
		authorization = "Bearer " + token
	} else if endpoint := knownTokenEndpoint(ref); endpoint != "" {
		token, err := c.fetchToken(ctx, ref, creds, endpoint, key)
		if err != nil {
			return response{}, err
		}
		authorization = "Bearer " + token
	}

	resp, err := c.send(ctx, method, target, accept, authorization)
	if err != nil || resp.status != http.StatusUnauthorized {
		return resp, err
	}

	challenge := resp.header.Get("WWW-Authenticate")
	switch scheme, params := parseChallenge(challenge); scheme {
	case "bearer":
		endpoint, ok := tokenEndpoint(params["realm"], params["service"], ref)
		if !ok {
			return resp, nil
		}
		c.forget(key)
		token, err := c.fetchToken(ctx, ref, creds, endpoint, key)
		if err != nil {
			return response{}, err
		}
		return c.send(ctx, method, target, accept, "Bearer "+token)
	case "basic":
		if creds.hasBasic() {
			return c.send(ctx, method, target, accept, basic(creds))
		}
	}
	return resp, nil
}

func basic(creds Credentials) string {
	req := &http.Request{Header: http.Header{}}
	req.SetBasicAuth(creds.Username, creds.Password)
	return req.Header.Get("Authorization")
}

// knownTokenEndpoint saves the challenge round trip on the two main registries.
func knownTokenEndpoint(ref Ref) string {
	switch ref.Registry {
	case DockerHub:
		u, _ := tokenEndpoint("https://auth.docker.io/token", "registry.docker.io", ref)
		return u
	case "ghcr.io":
		u, _ := tokenEndpoint("https://ghcr.io/token", "ghcr.io", ref)
		return u
	}
	return ""
}

func tokenEndpoint(realm, service string, ref Ref) (string, bool) {
	u, err := url.Parse(realm)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return "", false
	}
	q := u.Query()
	if service != "" {
		q.Set("service", service)
	}
	q.Set("scope", "repository:"+ref.Repository+":pull")
	u.RawQuery = q.Encode()
	return u.String(), true
}

func (c *Client) fetchToken(ctx context.Context, ref Ref, creds Credentials, endpoint, key string) (string, error) {
	authorization := ""
	switch {
	case creds.hasBasic():
		authorization = basic(creds)
	case creds.Token != "" && ref.Registry == "ghcr.io":
		authorization = "Bearer " + creds.Token
	}
	resp, err := c.send(ctx, http.MethodGet, endpoint, "application/json", authorization)
	if err != nil {
		return "", err
	}
	// The server token is configured for the Git API: when ghcr.io refuses it,
	// public images still answer anonymously.
	if !creds.hasBasic() && authorization != "" &&
		(resp.status == http.StatusUnauthorized || resp.status == http.StatusForbidden) {
		if resp, err = c.send(ctx, http.MethodGet, endpoint, "application/json", ""); err != nil {
			return "", err
		}
	}
	if resp.status != http.StatusOK {
		return "", statusError(resp.status, "a token for "+ref.String())
	}
	var body struct {
		Token       string `json:"token"`
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if err := json.Unmarshal(resp.body, &body); err != nil {
		return "", unavailable("unreadable token answer: %v", err)
	}
	if body.Token == "" {
		body.Token = body.AccessToken
	}
	if body.Token == "" {
		return "", unavailable("empty token for %s", ref.String())
	}
	// 60 s is the lifetime the token specification assumes when none is given.
	ttl := time.Duration(max(body.ExpiresIn, 60)-30) * time.Second
	c.mu.Lock()
	c.tokens[key] = cachedToken{value: body.Token, expires: time.Now().Add(ttl)}
	c.mu.Unlock()
	return body.Token, nil
}

func tokenKey(ref Ref, creds Credentials) string {
	sum := sha256.Sum256([]byte(creds.Username + "\x00" + creds.Password + "\x00" + creds.Token))
	return ref.String() + "\x00" + string(sum[:])
}

func (c *Client) cached(key string) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	t, ok := c.tokens[key]
	if !ok || time.Now().After(t.expires) {
		delete(c.tokens, key)
		return ""
	}
	return t.value
}

func (c *Client) forget(key string) {
	c.mu.Lock()
	delete(c.tokens, key)
	c.mu.Unlock()
}

// parseChallenge reads `Bearer realm="…",service="…"`. A quoted value may hold
// commas (scope="repository:a/b:pull,push").
func parseChallenge(header string) (scheme string, params map[string]string) {
	params = map[string]string{}
	scheme, rest, _ := strings.Cut(strings.TrimSpace(header), " ")
	for rest != "" {
		name, after, ok := strings.Cut(rest, "=")
		if !ok {
			break
		}
		var value string
		if quoted, isQuoted := strings.CutPrefix(after, `"`); isQuoted {
			value, rest, _ = strings.Cut(quoted, `"`)
			_, rest, _ = strings.Cut(rest, ",")
		} else {
			value, rest, _ = strings.Cut(after, ",")
		}
		params[strings.ToLower(strings.TrimSpace(name))] = value
	}
	return strings.ToLower(scheme), params
}
