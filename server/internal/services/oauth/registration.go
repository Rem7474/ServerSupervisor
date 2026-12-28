package oauth

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"unicode"

	"github.com/google/uuid"
	"github.com/zitadel/oidc/v3/pkg/oidc"

	"github.com/serversupervisor/server/internal/database"
)

const (
	// RegistrationPath is where a client describes itself (RFC 7591).
	RegistrationPath = "/oauth/register"

	registeredPrefix     = "ssc_"
	registrationMaxBytes = 16 << 10
	maxRedirectURIs      = 10
	maxRedirectURILen    = 1000
	// maxUnusedClients bounds what callers without an account can store.
	maxUnusedClients = 1000
)

var errClientUnknown = errors.New("client is not registered")

// client resolves a client_id: one this server gave at registration, or the
// address of a metadata document.
func (s *Service) client(ctx context.Context, id string) (*client, error) {
	if !strings.HasPrefix(id, registeredPrefix) {
		return s.clients.get(ctx, id)
	}
	if !s.clients.open() {
		return nil, errClientNotAllowed
	}
	c, err := s.repo.GetOAuthClient(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errClientUnknown
	}
	if err != nil {
		return nil, err
	}
	return &client{id: c.ID, name: c.Name, redirects: c.RedirectURIs}, nil
}

type registrationError struct {
	Code        string `json:"error"`
	Description string `json:"error_description"`
}

func (e *registrationError) Error() string { return e.Code + ": " + e.Description }

// registration is the metadata of a client, in a request and in its answer.
type registration struct {
	ClientID      string   `json:"client_id,omitempty"`
	IssuedAt      int64    `json:"client_id_issued_at,omitempty"`
	ClientName    string   `json:"client_name,omitempty"`
	RedirectURIs  []string `json:"redirect_uris"`
	GrantTypes    []string `json:"grant_types,omitempty"`
	ResponseTypes []string `json:"response_types,omitempty"`
	AuthMethod    string   `json:"token_endpoint_auth_method,omitempty"`
}

// RegistrationHandler lets any client register itself. Registering gives no
// right: an account still has to allow the client on the consent page.
func (s *Service) RegistrationHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		status, body := s.register(w, r)
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(body)
	})
}

func (s *Service) register(w http.ResponseWriter, r *http.Request) (int, any) {
	ctx := r.Context()
	invalid := func(msg string) (int, any) {
		return http.StatusBadRequest, &registrationError{"invalid_client_metadata", msg}
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		return http.StatusMethodNotAllowed, &registrationError{"invalid_request", "method not allowed"}
	}
	if ct, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || ct != "application/json" {
		return invalid("content type must be application/json")
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, registrationMaxBytes))
	if err != nil {
		return invalid("body is too large or unreadable")
	}
	var in registration
	if err := json.Unmarshal(raw, &in); err != nil {
		return invalid("malformed JSON")
	}
	if len(in.GrantTypes) > 0 && !slices.Contains(in.GrantTypes, string(oidc.GrantTypeCode)) {
		return invalid("the authorization_code grant is required")
	}
	if len(in.ResponseTypes) > 0 && !slices.Contains(in.ResponseTypes, string(oidc.ResponseTypeCode)) {
		return invalid("the code response type is required")
	}
	if n := len(in.RedirectURIs); n == 0 || n > maxRedirectURIs {
		return http.StatusBadRequest, &registrationError{"invalid_redirect_uri", "between 1 and 10 redirect_uris are required"}
	}
	for _, uri := range in.RedirectURIs {
		if err := validateRedirectURI(uri); err != nil {
			return http.StatusBadRequest, &registrationError{"invalid_redirect_uri", err.Error()}
		}
	}

	now := s.now()
	c := database.OAuthClient{
		ID: registeredPrefix + uuid.NewString(), Name: displayName(in.ClientName, redirectHost(in.RedirectURIs[0])),
		RedirectURIs: in.RedirectURIs, CreatedAt: now,
	}
	if err := s.repo.CreateOAuthClient(ctx, c, maxUnusedClients); err != nil {
		_ = internal(ctx, err)
		return http.StatusInternalServerError, &registrationError{"server_error", "internal error"}
	}
	s.audit(ctx, "", "oauth_client_register", auditDetails(c.ID, "name", c.Name, "redirect", redirectHost(c.RedirectURIs[0])), "success")
	// The answer states what was registered, which may differ from the request:
	// every client is public, whatever method it asked for.
	return http.StatusCreated, registration{
		ClientID: c.ID, IssuedAt: now.Unix(), ClientName: c.Name, RedirectURIs: c.RedirectURIs,
		GrantTypes:    []string{string(oidc.GrantTypeCode), string(oidc.GrantTypeRefreshToken)},
		ResponseTypes: []string{string(oidc.ResponseTypeCode)},
		AuthMethod:    string(oidc.AuthMethodNone),
	}
}

// refusedSchemes run code, read files or reach a program that is not a client
// when a browser opens them. Schemes starting with "ms-" are refused too.
var refusedSchemes = []string{
	"about", "blob", "chrome", "data", "edge", "file", "filesystem", "ftp", "http", "intent", "jar", "javascript",
	"mailto", "resource", "search", "search-ms", "shell", "sms", "smb", "ssh", "tel", "telnet", "vbscript", "view-source", "ws", "wss",
}

// validateRedirectURI accepts a website over https, a program listening on the
// user's own computer, and the private scheme of an installed application
// (RFC 8252).
func validateRedirectURI(uri string) error {
	u, err := url.Parse(uri)
	switch {
	case err != nil || u.Scheme == "" || len(uri) > maxRedirectURILen:
		return errors.New("redirect_uri is not a valid address")
	case strings.ContainsFunc(uri, func(r rune) bool { return r <= ' ' || r >= 0x7f }):
		return errors.New("redirect_uri must be plain ASCII without spaces")
	case u.User != nil || strings.Contains(uri, "#"):
		return errors.New("redirect_uri must not carry user info or a fragment")
	case len(redirectHost(uri)) > 255:
		return errors.New("redirect_uri host is too long")
	case isLoopbackURI(uri):
		return nil
	case u.Scheme == "https":
		if u.Hostname() == "" {
			return errors.New("redirect_uri has no host")
		}
		return nil
	case slices.Contains(refusedSchemes, u.Scheme) || strings.HasPrefix(u.Scheme, "ms-"):
		return errors.New("redirect_uri must use https, a loopback address or the application's own scheme")
	}
	return nil
}

// displayName cleans a name chosen by the client: no control or invisible
// character that could disguise it on the consent page.
func displayName(name, fallback string) string {
	name = strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return ' '
		}
		if !unicode.IsPrint(r) {
			return -1
		}
		return r
	}, strings.ToValidUTF8(name, ""))), " ")
	if name == "" {
		name = fallback
	}
	if r := []rune(name); len(r) > 100 {
		name = string(r[:100])
	}
	return name
}

// noForeignRedirect turns an error redirect into an error page. Anyone can
// register a client, so following it before the user has answered would let a
// link to this server lead to any website (RFC 9700 section 4.11.2).
type noForeignRedirect struct {
	http.ResponseWriter
	consent string
	blocked bool
}

func (w *noForeignRedirect) WriteHeader(status int) {
	to := w.Header().Get("Location")
	if to == "" || strings.HasPrefix(to, w.consent+"?") {
		w.ResponseWriter.WriteHeader(status)
		return
	}
	w.blocked = true
	out := registrationError{Code: "invalid_request"}
	if u, err := url.Parse(to); err == nil {
		q := u.Query()
		if q.Get("error") == "" { // sent back in the fragment
			q, _ = url.ParseQuery(u.EscapedFragment())
		}
		if q.Get("error") != "" {
			out.Code, out.Description = q.Get("error"), q.Get("error_description")
		}
	}
	w.Header().Del("Location")
	w.Header().Set("Content-Type", "application/json")
	w.ResponseWriter.WriteHeader(http.StatusBadRequest)
	_ = json.NewEncoder(w.ResponseWriter).Encode(out)
}

func (w *noForeignRedirect) Write(b []byte) (int, error) {
	if w.blocked {
		return len(b), nil // the body of the redirect
	}
	return w.ResponseWriter.Write(b)
}
