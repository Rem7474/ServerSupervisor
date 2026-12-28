// Package fakegithub is the GitHub API the tests of the pull requests talk to:
// one GitHub App, the repository octo/app and, outside what the account lists,
// other/lib.
package fakegithub

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/golang-jwt/jwt/v5"
)

const (
	UserToken    = "ghp_user-token"
	AppToken     = "ghs_installation-token"
	AppID        = 4242
	Installation = 77
	// WebhookSecret is what the conversion gives besides the key.
	WebhookSecret = "whsec-of-the-app"
)

// GitHub is changed through Set while a test runs.
type GitHub struct {
	*httptest.Server
	mu  sync.Mutex
	key *rsa.PrivateKey
	PEM string

	Private bool
	// Pulls are the GraphQL pull requests, RESTPulls those of an anonymous read.
	Pulls     []map[string]any
	RESTPulls []map[string]any
	// Broken answers every read of the pull requests with this status.
	Broken      int
	GraphErrors []map[string]any
	PRState     map[string]any
	AlertStatus int
	AlertBody   string
	// Limited refuses with an exhausted quota until LimitReset, a Unix time.
	Limited     bool
	LimitReset  int64
	Uninstalled bool
	Requests    []string
}

func New(t *testing.T) *GitHub {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	f := &GitHub{
		key:         key,
		PEM:         string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})),
		AlertStatus: http.StatusOK,
		LimitReset:  4000000000,
		AlertBody: `[{"number":3,"created_at":"2026-12-01T00:00:00Z",
			"dependency":{"package":{"ecosystem":"npm","name":"vite"},"manifest_path":"package.json","scope":"development"},
			"security_advisory":{"summary":"Path traversal","identifiers":[{"value":"CVE-2026-1"}]},
			"security_vulnerability":{"severity":"high","vulnerable_version_range":"< 8.4.2","first_patched_version":{"identifier":"8.4.2"}}}]`,
	}
	f.Server = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.Close)
	return f
}

const commitMessage = "Bumps x\n\n---\nupdated-dependencies:\n- dependency-name: vite\n  dependency-version: 8.4.2\n  dependency-type: direct:development\n...\n"

// Pull is a Dependabot pull request as GraphQL gives it.
func Pull(number int, sha string) map[string]any {
	commit := map[string]any{"message": commitMessage}
	return map[string]any{
		"number": number, "title": "Bump vite from 8.3.4 to 8.4.2", "body": "Bumps [vite](https://example.com) from 8.3.4 to 8.4.2.",
		"isDraft": false, "mergeable": "MERGEABLE", "createdAt": "2026-12-01T00:00:00Z", "updatedAt": "2026-12-02T00:00:00Z",
		"baseRefName": "main", "headRefName": "dependabot/npm_and_yarn/vite-8.4.2", "headRefOid": sha,
		"author":      map[string]any{"login": "dependabot", "__typename": "Bot"},
		"firstCommit": map[string]any{"nodes": []any{map[string]any{"commit": commit}}},
		"lastCommit": map[string]any{"nodes": []any{map[string]any{"commit": map[string]any{
			"statusCheckRollup": map[string]any{"state": "SUCCESS"}}}}},
	}
}

// RESTPull is the same pull request as REST lists it, without its commit.
func RESTPull(number int, sha string) map[string]any {
	return map[string]any{
		"number": number, "title": "Bump vite from 8.3.4 to 8.4.2", "body": "Bumps [vite](https://example.com) from 8.3.4 to 8.4.2.",
		"created_at": "2026-12-01T00:00:00Z", "updated_at": "2026-12-02T00:00:00Z",
		"user": map[string]any{"login": "dependabot[bot]", "type": "Bot"}, "base": map[string]any{"ref": "main"},
		"head": map[string]any{"ref": "dependabot/npm_and_yarn/vite-8.4.2", "sha": sha},
	}
}

// Set changes what GitHub answers.
func (f *GitHub) Set(change func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	change()
}

// Sent returns the requests received so far.
func (f *GitHub) Sent() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.Requests...)
}

// Secrets are the values no answer and no log may hold.
func (f *GitHub) Secrets() []string {
	return []string{UserToken, AppToken, "PRIVATE KEY", f.PEM[40:80], WebhookSecret}
}

func (f *GitHub) appJWT(r *http.Request) bool {
	raw := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	token, err := jwt.Parse(raw, func(*jwt.Token) (any, error) { return &f.key.PublicKey, nil }, jwt.WithValidMethods([]string{"RS256"}))
	if err != nil {
		return false
	}
	issuer, _ := token.Claims.GetIssuer()
	return issuer == strconv.Itoa(AppID)
}

func (f *GitHub) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Requests = append(f.Requests, r.Method+" "+r.URL.Path)
	reply := func(status int, body any) {
		w.WriteHeader(status)
		if s, ok := body.(string); ok {
			_, _ = w.Write([]byte(s))
			return
		}
		_ = json.NewEncoder(w).Encode(body)
	}
	message := func(status int, m string) { reply(status, map[string]string{"message": m}) }
	auth := r.Header.Get("Authorization")
	repo := map[string]any{"name": "app", "private": f.Private, "owner": map[string]any{"login": "octo"}}

	switch r.URL.Path {
	case "/app-manifests/good-code/conversions":
		reply(201, map[string]any{"id": AppID, "slug": "ss-test", "pem": f.PEM, "webhook_secret": WebhookSecret,
			"owner": map[string]any{"login": "octo"}})
		return
	case "/app/installations/77", "/app/installations/77/access_tokens", "/app/installations", "/app/installations/99":
		switch {
		case !f.appJWT(r):
			message(401, "Bad credentials")
		case r.URL.Path == "/app/installations/99", f.Uninstalled && r.URL.Path != "/app/installations":
			message(404, "Not Found")
		case r.URL.Path == "/app/installations/77":
			reply(200, map[string]any{"id": Installation, "app_id": AppID})
		case r.URL.Path == "/app/installations" && f.Uninstalled:
			reply(200, []any{})
		case r.URL.Path == "/app/installations":
			reply(200, []any{map[string]any{"id": Installation, "app_id": AppID}})
		default:
			reply(201, map[string]any{"token": AppToken})
		}
		return
	}
	if auth != "Bearer "+UserToken && auth != "Bearer "+AppToken {
		if auth != "" {
			message(401, "Bad credentials")
			return
		}
		if f.Private {
			message(404, "Not Found")
			return
		}
	}
	if f.Limited {
		w.Header().Set("X-RateLimit-Remaining", "0")
		w.Header().Set("X-RateLimit-Reset", strconv.FormatInt(f.LimitReset, 10))
		message(403, "API rate limit exceeded")
		return
	}
	switch r.URL.Path {
	case "/user":
		reply(200, map[string]any{"login": "octocat"})
	case "/user/repos":
		reply(200, []any{repo})
	case "/installation/repositories":
		reply(200, map[string]any{"total_count": 1, "repositories": []any{repo}})
	case "/repos/octo/app":
		reply(200, repo)
	case "/repos/other/lib":
		reply(200, map[string]any{"name": "lib", "private": false, "owner": map[string]any{"login": "other"}})
	case "/graphql":
		var query struct {
			Variables struct {
				Name string `json:"name"`
			} `json:"variables"`
		}
		_ = json.NewDecoder(r.Body).Decode(&query)
		if f.Broken != 0 {
			message(f.Broken, "boom")
			return
		}
		pulls := f.Pulls
		if query.Variables.Name != "app" {
			pulls = []map[string]any{}
		}
		reply(200, map[string]any{"errors": f.GraphErrors, "data": map[string]any{"repository": map[string]any{
			"pullRequests": map[string]any{"pageInfo": map[string]any{"hasNextPage": false}, "nodes": pulls}}}})
	case "/repos/octo/app/pulls":
		reply(200, f.RESTPulls)
	case "/repos/octo/app/pulls/7":
		reply(200, f.PRState)
	case "/repos/octo/app/pulls/7/commits":
		reply(200, []any{map[string]any{"commit": map[string]any{"message": commitMessage}}})
	case "/repos/octo/app/dependabot/alerts", "/repos/other/lib/dependabot/alerts":
		reply(f.AlertStatus, f.AlertBody)
	default:
		message(404, "Not Found")
	}
}
