package gitprovider

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

// answering serves one handler as the GitHub API.
func answering(t *testing.T, serve http.HandlerFunc) *GitHub {
	t.Helper()
	server := httptest.NewServer(serve)
	t.Cleanup(server.Close)
	return NewGitHubAt(server.URL, nil)
}

func statusOf(err error) int {
	var api *APIError
	if errors.As(err, &api) {
		return api.Status
	}
	return 0
}

const graphNode = `{"number":%d,"title":"t","isDraft":true,"mergeable":"CONFLICTING","headRefOid":"abc",
	"author":null,"firstCommit":{"nodes":[]},"lastCommit":{"nodes":[{"commit":{"statusCheckRollup":%s}}]}}`

func node(number int, rollup string) string {
	return strings.Replace(strings.Replace(graphNode, "%d", strconv.Itoa(number), 1), "%s", rollup, 1)
}

func page(next bool, nodes string) string {
	return `{"data":{"repository":{"pullRequests":{"pageInfo":{"hasNextPage":` + strconv.FormatBool(next) +
		`,"endCursor":"c1"},"nodes":[` + nodes + `]}}}}`
}

func TestGraphQLPullRequests(t *testing.T) {
	gh := answering(t, func(w http.ResponseWriter, r *http.Request) {
		var query struct {
			Variables struct {
				After *string `json:"after"`
			} `json:"variables"`
		}
		_ = json.NewDecoder(r.Body).Decode(&query)
		if query.Variables.After == nil {
			_, _ = w.Write([]byte(page(true, node(1, `{"state":"ERROR"}`))))
			return
		}
		_, _ = w.Write([]byte(page(false, node(2, "null"))))
	})
	pulls, complete, err := gh.TokenReader("t").ListOpenPullRequests(context.Background(), "octo", "app")
	if err != nil || !complete || len(pulls) != 2 {
		t.Fatalf("%+v %t %v", pulls, complete, err)
	}
	first, second := pulls[0], pulls[1]
	if first.CIState != "failure" || first.Mergeable != "conflicting" || !first.Draft || first.Author != "" {
		t.Errorf("first %+v", first)
	}
	if second.CIState != "none" {
		t.Errorf("without checks: %q", second.CIState)
	}
}

// An answer that is not whole must fail: pull requests missing from it would be
// taken for closed ones.
func TestGraphQLPartialAnswers(t *testing.T) {
	answer := ""
	gh := answering(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(answer)) })
	list := func() ([]PullRequest, bool, error) {
		return gh.TokenReader("t").ListOpenPullRequests(context.Background(), "octo", "app")
	}
	for name, tc := range map[string]struct {
		body   string
		status int
	}{
		"not found":     {`{"errors":[{"type":"NOT_FOUND","message":"x"}]}`, http.StatusNotFound},
		"forbidden":     {`{"errors":[{"type":"FORBIDDEN","message":"x"}]}`, http.StatusForbidden},
		"other error":   {`{"errors":[{"message":"timeout"}]}`, 0},
		"no repository": {`{"data":{"repository":null}}`, 0},
		"missing node":  {page(false, "null"), 0},
	} {
		answer = tc.body
		if pulls, _, err := list(); err == nil || statusOf(err) != tc.status || pulls != nil {
			t.Errorf("%s: %v %v", name, pulls, err)
		}
	}

	answer = `{"errors":[{"type":"RATE_LIMITED","message":"x"}]}`
	var limited *RateLimitError
	if _, _, err := list(); !errors.As(err, &limited) || !limited.Reset.After(time.Now()) {
		t.Errorf("rate limit: %v", err)
	}

	// Only the checks refused: the rest is read, their state unknown.
	answer = `{"errors":[{"type":"FORBIDDEN","path":["repository","pullRequests","nodes",0,"statusCheckRollup"]}],` +
		page(false, node(1, "null"))[1:]
	pulls, _, err := list()
	if err != nil || len(pulls) != 1 || pulls[0].CIState != "unknown" {
		t.Errorf("refused checks: %+v %v", pulls, err)
	}

	// More pages than are read: the list says it is incomplete.
	answer = page(true, node(1, "null"))
	if _, complete, err := list(); err != nil || complete {
		t.Errorf("endless pages: %t %v", complete, err)
	}
}

func TestAnonymousPullRequests(t *testing.T) {
	var base string
	gh := answering(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" || r.URL.Path != "/repos/octo/app/pulls" {
			w.WriteHeader(http.StatusTeapot)
			return
		}
		if r.URL.Query().Get("page") != "2" {
			w.Header().Set("Link", `<`+base+`/repos/octo/app/pulls?page=2>; rel="next"`)
			_, _ = w.Write([]byte(`[{"number":1,"user":{"login":"dependabot[bot]","type":"Bot"},"head":{"sha":"abc","ref":"b"}}]`))
			return
		}
		_, _ = w.Write([]byte(`[{"number":2,"user":null}]`))
	})
	base = gh.api
	pulls, complete, err := gh.TokenReader("").ListOpenPullRequests(context.Background(), "octo", "app")
	if err != nil || !complete || len(pulls) != 2 {
		t.Fatalf("%+v %t %v", pulls, complete, err)
	}
	if !pulls[0].AuthorIsBot || pulls[0].HeadSHA != "abc" || pulls[0].CIState != "unknown" || pulls[1].Author != "" {
		t.Errorf("%+v", pulls)
	}
}

func TestDependencyAlerts(t *testing.T) {
	status, body := http.StatusOK, `[{"number":1,"security_advisory":{"identifiers":[]},"security_vulnerability":{"severity":"low","first_patched_version":null}}]`
	gh := answering(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	})
	list := func() ([]DependencyAlert, error) {
		return gh.TokenReader("t").ListDependencyAlerts(context.Background(), "octo", "app")
	}
	// An advisory without a fix has no fixed version.
	if alerts, err := list(); err != nil || len(alerts) != 1 || alerts[0].FixedVersion != "" || alerts[0].Identifiers == nil {
		t.Fatalf("%+v %v", alerts, err)
	}

	status = http.StatusForbidden
	for _, m := range []string{"Dependabot alerts are disabled for this repository.", "Dependabot alerts are not available for archived repositories."} {
		body = `{"message":"` + m + `"}`
		if _, err := list(); !errors.Is(err, ErrAlertsDisabled) {
			t.Errorf("%s: %v", m, err)
		}
	}
	body = `{"message":"Resource not accessible by integration"}`
	if _, err := list(); errors.Is(err, ErrAlertsDisabled) || statusOf(err) != http.StatusForbidden {
		t.Errorf("refused: %v", err)
	}
}

func TestRateLimitAnswers(t *testing.T) {
	header := http.Header{}
	status, message := http.StatusForbidden, ""
	gh := answering(t, func(w http.ResponseWriter, _ *http.Request) {
		for k, v := range header {
			w.Header()[k] = v
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(`{"message":"` + message + `"}`))
	})
	reset := func() (time.Duration, error) {
		_, err := gh.Login(context.Background(), "t")
		var limited *RateLimitError
		if errors.As(err, &limited) {
			return time.Until(limited.Reset).Round(time.Minute), err
		}
		return 0, err
	}
	for name, tc := range map[string]struct {
		header  map[string]string
		status  int
		message string
		want    time.Duration
	}{
		"retry after":      {map[string]string{"Retry-After": "120"}, 403, "", 2 * time.Minute},
		"exhausted quota":  {map[string]string{"X-Ratelimit-Remaining": "0", "X-Ratelimit-Reset": strconv.FormatInt(time.Now().Add(time.Hour).Unix(), 10)}, 403, "", time.Hour},
		"secondary limit":  {nil, 403, "You have exceeded a secondary rate limit.", time.Minute},
		"too many":         {nil, 429, "", time.Minute},
		"refused, not due": {nil, 403, "Resource not accessible", 0},
	} {
		header, status, message = http.Header{}, tc.status, tc.message
		for k, v := range tc.header {
			header.Set(k, v)
		}
		got, err := reset()
		if got != tc.want || err == nil {
			t.Errorf("%s: %s %v", name, got, err)
		}
	}
}

func TestAppInstallation(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	pemKey := string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)}))
	status, body := http.StatusOK, ""
	gh := answering(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	})
	ctx := context.Background()
	check := func() (bool, error) { return gh.CheckInstallation(ctx, 1, pemKey, 5) }

	// An installation of another App is not ours.
	for name, tc := range map[string]struct {
		status int
		body   string
		ok     bool
		failed bool
	}{
		"ours":        {200, `{"id":5,"app_id":1}`, true, false},
		"another app": {200, `{"id":5,"app_id":2}`, false, false},
		"unknown":     {404, `{}`, false, false},
		"github down": {502, `{}`, false, true},
	} {
		status, body = tc.status, tc.body
		if ok, err := check(); ok != tc.ok || (err != nil) != tc.failed {
			t.Errorf("%s: %t %v", name, ok, err)
		}
	}

	status, body = http.StatusOK, `[]`
	if id, err := gh.FindInstallation(ctx, 1, pemKey); id != 0 || err != nil {
		t.Errorf("not installed: %d %v", id, err)
	}
	status, body = http.StatusCreated, `{"id":1}`
	if _, err := gh.ConvertManifest(ctx, "code"); err == nil {
		t.Error("an App without a key was accepted")
	}

	if _, err := gh.CheckInstallation(ctx, 1, "not a key", 5); err == nil {
		t.Error("unreadable key")
	}
	if _, err := gh.FindInstallation(ctx, 1, "not a key"); err == nil {
		t.Error("unreadable key")
	}
	if _, err := gh.InstallationReader(ctx, 1, "not a key", 5); err == nil {
		t.Error("unreadable key")
	}
}

func TestInstallationReaderAndOnePullRequest(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	pemKey := string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)}))
	var base string
	gh := answering(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/app/installations/5/access_tokens" {
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"token":"ghs_t"}`))
			return
		}
		if r.URL.Path == "/app/installations/6/access_tokens" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if r.Header.Get("Authorization") != "Bearer ghs_t" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.RequestURI() {
		case "/installation/repositories?per_page=100":
			w.Header().Set("Link", `<`+base+`/installation/repositories?page=2>; rel="next"`)
			_, _ = w.Write([]byte(`{"repositories":[{"name":"a","owner":{"login":"o"}}]}`))
		case "/installation/repositories?page=2":
			_, _ = w.Write([]byte(`{"repositories":[{"name":"b","private":true,"owner":{"login":"o"}}]}`))
		case "/repos/o/a/pulls/1":
			_, _ = w.Write([]byte(`{"state":"closed","merged":true,"closed_at":"2026-12-20T00:00:00Z"}`))
		case "/repos/o/a/pulls/1/commits?per_page=1":
			_, _ = w.Write([]byte(`[{"commit":{"message":"m"}}]`))
		case "/repos/o/a/pulls/2/commits?per_page=1":
			_, _ = w.Write([]byte(`[]`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})
	base = gh.api
	ctx := context.Background()
	reader, err := gh.InstallationReader(ctx, 1, pemKey, 5)
	if err != nil {
		t.Fatal(err)
	}
	repos, err := reader.ListRepositories(ctx)
	if err != nil || len(repos) != 2 || repos[1] != (RemoteRepository{Owner: "o", Name: "b", Private: true}) {
		t.Errorf("%+v %v", repos, err)
	}
	if state, at, err := reader.GetPullRequestState(ctx, "o", "a", 1); err != nil || state != "merged" || at == nil {
		t.Errorf("%q %v %v", state, at, err)
	}
	if m, err := reader.FirstCommitMessage(ctx, "o", "a", 1); err != nil || m != "m" {
		t.Errorf("%q %v", m, err)
	}
	if m, err := reader.FirstCommitMessage(ctx, "o", "a", 2); err != nil || m != "" {
		t.Errorf("without commit: %q %v", m, err)
	}
	if _, err := gh.InstallationReader(ctx, 1, pemKey, 6); statusOf(err) != http.StatusNotFound {
		t.Errorf("removed installation: %v", err)
	}
}
