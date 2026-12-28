package registry

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
)

const (
	digestA = "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	digestB = "sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	digestC = "sha256:cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"
	digestD = "sha256:dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd"
)

// fakeNet serves every host name from one TLS test server, so that a test sees
// which host a request was meant for.
type fakeNet struct {
	mu       sync.Mutex
	requests []string
	auth     map[string][]string // host → Authorization headers received
}

func newFake(t *testing.T, handler http.HandlerFunc) (*Client, *fakeNet) {
	t.Helper()
	net := &fakeNet{auth: map[string][]string{}}
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := r.Header.Get("X-Test-Host")
		r.Host = host
		net.mu.Lock()
		net.requests = append(net.requests, r.Method+" "+host+r.URL.Path)
		net.auth[host] = append(net.auth[host], r.Header.Get("Authorization"))
		net.mu.Unlock()
		handler(w, r)
	}))
	t.Cleanup(srv.Close)
	target, _ := url.Parse(srv.URL)
	base := srv.Client()
	inner := base.Transport
	base.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		clone := r.Clone(r.Context())
		clone.Header.Set("X-Test-Host", r.URL.Host)
		clone.URL.Host = target.Host
		clone.Host = target.Host
		resp, err := inner.RoundTrip(clone)
		if resp != nil {
			resp.Request = r
		}
		return resp, err
	})
	return New(base), net
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func (n *fakeNet) count(prefix string) int {
	n.mu.Lock()
	defer n.mu.Unlock()
	total := 0
	for _, r := range n.requests {
		if strings.HasPrefix(r, prefix) {
			total++
		}
	}
	return total
}

func TestParseRef(t *testing.T) {
	for image, want := range map[string]string{
		"redis":                            DockerHub + "/library/redis",
		"library/redis":                    DockerHub + "/library/redis",
		"docker.io/library/redis":          DockerHub + "/library/redis",
		"docker.io/redis":                  DockerHub + "/library/redis",
		"index.docker.io/library/redis":    DockerHub + "/library/redis",
		"registry-1.docker.io/redis":       DockerHub + "/library/redis",
		"docker.io/valkey/valkey":          DockerHub + "/valkey/valkey",
		"valkey/valkey:9":                  DockerHub + "/valkey/valkey",
		"ghcr.io/org/app":                  "ghcr.io/org/app",
		"ghcr.io/org/app@" + digestA:       "ghcr.io/org/app",
		"registry.lan:5000/team/app:1.2":   "registry.lan:5000/team/app",
		"localhost/app":                    "localhost/app",
		"ghcr.io/nextcloud-releases/aio-n": "ghcr.io/nextcloud-releases/aio-n",
	} {
		ref, err := ParseRef(image)
		if err != nil || ref.String() != want {
			t.Errorf("ParseRef(%q) = %q, %v; want %q", image, ref.String(), err, want)
		}
	}
	for _, image := range []string{"", "ghcr.io/../x", "ghcr.io/a?x=1", "ev il.io/x", "user@host.io/x", "Upper/Case"} {
		if ref, err := ParseRef(image); err == nil {
			t.Errorf("ParseRef(%q) accepted as %q", image, ref.String())
		}
	}
}

func ref(t *testing.T, image string) Ref {
	t.Helper()
	r, err := ParseRef(image)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// bearer wraps a registry handler behind a token challenge.
func bearer(realm string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/token" {
			_, _ = w.Write([]byte(`{"token":"tok","expires_in":300}`))
			return
		}
		if r.Header.Get("Authorization") != "Bearer tok" {
			w.Header().Set("WWW-Authenticate", `Bearer realm="`+realm+`",service="reg",scope="repository:a:pull,push"`)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		next(w, r)
	}
}

func TestDigestUsesHEADAndOneToken(t *testing.T) {
	client, net := newFake(t, bearer("https://auth.example.com/token", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Docker-Content-Digest", digestA)
	}))
	r := ref(t, "reg.example.com/a/b")
	for _, tag := range []string{"1", "2"} {
		digest, err := client.Digest(context.Background(), r, tag, Credentials{Username: "u", Password: "p"})
		if err != nil || digest != digestA {
			t.Fatalf("digest = %q, %v", digest, err)
		}
	}
	if net.count("GET reg.example.com") != 0 {
		t.Errorf("manifest read with GET: %v", net.requests)
	}
	if got := net.count("GET auth.example.com/token"); got != 1 {
		t.Errorf("tokens asked = %d, want 1", got)
	}
	// The credentials go to the advertised realm, never to the registry itself.
	for _, a := range net.auth["reg.example.com"] {
		if strings.HasPrefix(a, "Basic") {
			t.Errorf("Basic credentials sent to a Bearer registry")
		}
	}
	if !strings.HasPrefix(net.auth["auth.example.com"][0], "Basic ") {
		t.Errorf("realm received %q", net.auth["auth.example.com"][0])
	}
}

func TestPlainHTTPRealmIsRefused(t *testing.T) {
	client, net := newFake(t, bearer("http://auth.example.com/token", func(http.ResponseWriter, *http.Request) {}))
	_, err := client.Digest(context.Background(), ref(t, "reg.example.com/a"), "1", Credentials{Username: "u", Password: "p"})
	if !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("err = %v, want ErrUnauthorized", err)
	}
	if net.count("GET auth.example.com") != 0 {
		t.Errorf("a plain http realm was called")
	}
}

func TestDigestFallsBackToGETAndRejectsAnEmptyDigest(t *testing.T) {
	client, net := newFake(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/manifests/ok") {
			w.Header().Set("Docker-Content-Digest", digestA)
		}
	})
	r := ref(t, "reg.example.com/a")
	digest, err := client.Digest(context.Background(), r, "ok", Credentials{})
	if err != nil || digest != digestA {
		t.Fatalf("digest = %q, %v", digest, err)
	}
	// A 200 without digest (what a web page answers) is never a success.
	if _, err := client.Digest(context.Background(), r, "empty", Credentials{}); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("empty digest: err = %v", err)
	}
	if net.count("HEAD ") != 2 {
		t.Errorf("requests = %v", net.requests)
	}
}

func TestDockerIOSpellingsReachTheRegistryAPI(t *testing.T) {
	client, net := newFake(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Host == "auth.docker.io" {
			_, _ = w.Write([]byte(`{"token":"tok"}`))
			return
		}
		w.Header().Set("Docker-Content-Digest", digestA)
	})
	if _, err := client.Digest(context.Background(), ref(t, "docker.io/x/y"), "1", Credentials{Token: "github-pat"}); err != nil {
		t.Fatal(err)
	}
	if net.count("HEAD "+DockerHub+"/v2/x/y/manifests/1") != 1 || net.count("HEAD docker.io") != 0 {
		t.Errorf("requests = %v", net.requests)
	}
	for host, headers := range net.auth {
		for _, h := range headers {
			if strings.Contains(h, "github-pat") {
				t.Errorf("the GitHub token reached %s", host)
			}
		}
	}
}

func TestGitHubTokenOnlyReachesGHCRAndFallsBackToAnonymous(t *testing.T) {
	client, net := newFake(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/token" {
			if r.Header.Get("Authorization") != "" {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			_, _ = w.Write([]byte(`{"token":"anon"}`))
			return
		}
		w.Header().Set("Docker-Content-Digest", digestA)
	})
	if _, err := client.Digest(context.Background(), ref(t, "ghcr.io/o/a"), "1", Credentials{Token: "pat"}); err != nil {
		t.Fatal(err)
	}
	if got := net.auth["ghcr.io"]; len(got) != 3 || got[0] != "Bearer pat" || got[1] != "" || got[2] != "Bearer anon" {
		t.Errorf("ghcr.io received %q", got)
	}
}

func TestTypedErrors(t *testing.T) {
	for status, want := range map[int]error{
		http.StatusNotFound: ErrNotFound, http.StatusForbidden: ErrUnauthorized,
		http.StatusTooManyRequests: ErrRateLimited, http.StatusBadGateway: ErrUnavailable,
	} {
		client, net := newFake(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) })
		_, err := client.Digest(context.Background(), ref(t, "reg.example.com/a"), "1", Credentials{})
		if !errors.Is(err, want) {
			t.Errorf("status %d: err = %v", status, err)
		}
		if net.count("GET ") != 0 {
			t.Errorf("status %d: retried with GET", status)
		}
	}
	// A refused token is reported as such.
	client, _ := newFake(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusForbidden) })
	if _, err := client.Digest(context.Background(), ref(t, "ghcr.io/o/a"), "1", Credentials{}); !errors.Is(err, ErrUnauthorized) {
		t.Errorf("token status ignored: %v", err)
	}
}

func TestRedirectDoesNotCarryCredentialsToAnotherHost(t *testing.T) {
	client, net := newFake(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Host == "cdn.reg.example.com":
			_, _ = w.Write([]byte(`{"config":{"Env":["A=1"]}}`))
		case r.Header.Get("Authorization") == "":
			w.Header().Set("WWW-Authenticate", `Basic realm="x"`)
			w.WriteHeader(http.StatusUnauthorized)
		case strings.Contains(r.URL.Path, "/manifests/"):
			_, _ = w.Write([]byte(`{"config":{"digest":"` + digestB + `"}}`))
		default:
			// A subdomain is another host too.
			http.Redirect(w, r, "https://cdn.reg.example.com/blob", http.StatusTemporaryRedirect)
		}
	})
	img, err := client.Image(context.Background(), ref(t, "reg.example.com/a"), digestA, Credentials{Username: "u", Password: "p"})
	if err != nil || img.Env["A"] != "1" {
		t.Fatalf("image = %+v, %v", img, err)
	}
	for _, h := range net.auth["cdn.reg.example.com"] {
		if h != "" {
			t.Errorf("credentials reached the redirect target: %q", h)
		}
	}
}

func TestImageReadsTheAmd64PlatformOfAnIndex(t *testing.T) {
	client, _ := newFake(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/manifests/"+digestA):
			_, _ = w.Write([]byte(`{"annotations":{"org.opencontainers.image.version":"1.2.3"},"manifests":[
				{"digest":"` + digestC + `","platform":{"os":"linux","architecture":"arm64"}},
				{"digest":"` + digestD + `","platform":{"os":"unknown","architecture":"unknown"}},
				{"digest":"` + digestB + `","platform":{"os":"linux","architecture":"amd64"}}]}`))
		case strings.HasSuffix(r.URL.Path, "/manifests/"+digestB):
			_, _ = w.Write([]byte(`{"config":{"digest":"` + digestD + `"}}`))
		case strings.HasSuffix(r.URL.Path, "/blobs/"+digestD):
			_, _ = w.Write([]byte(`{"created":"2026-08-18T10:00:00Z","config":{"Labels":{"l":"v"},"Env":["X=a=b"]}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})
	img, err := client.Image(context.Background(), ref(t, "reg.example.com/a"), TrimDigest(digestA), Credentials{})
	if err != nil {
		t.Fatal(err)
	}
	if img.Labels["l"] != "v" || img.Env["X"] != "a=b" || img.Created.Year() != 2026 ||
		img.Annotations["org.opencontainers.image.version"] != "1.2.3" {
		t.Errorf("image = %+v", img)
	}
	if len(img.PlatformDigests) != 2 || img.PlatformDigests[0] != digestB || img.PlatformDigests[1] != digestC {
		t.Errorf("platforms = %v", img.PlatformDigests)
	}
}

func TestTagsFollowPagesOnTheSameHostOnly(t *testing.T) {
	client, net := newFake(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("last") {
		case "":
			w.Header().Set("Link", `</v2/a/tags/list?last=1.0&n=2>; rel="next"`)
			_, _ = w.Write([]byte(`{"tags":["0.9","1.0"]}`))
		case "1.0":
			if r.Host == "evil.example.com" {
				w.Header().Set("Link", `<https://other.example.com/x>; rel="next"`)
			}
			_, _ = w.Write([]byte(`{"tags":["2.0"]}`))
		}
	})
	tags, err := client.Tags(context.Background(), ref(t, "reg.example.com/a"), Credentials{})
	if err != nil || strings.Join(tags, " ") != "0.9 1.0 2.0" {
		t.Fatalf("tags = %v, %v", tags, err)
	}
	if _, err := client.Tags(context.Background(), ref(t, "evil.example.com/a"), Credentials{}); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("foreign next page: %v", err)
	}
	if net.count("GET other.example.com") != 0 {
		t.Errorf("the foreign page was fetched")
	}
}

func TestTagsStopAtThePageLimit(t *testing.T) {
	client, net := newFake(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Link", `</v2/a/tags/list?last=x>; rel="next"`)
		_, _ = w.Write([]byte(`{"tags":["1"]}`))
	})
	tags, err := client.Tags(context.Background(), ref(t, "reg.example.com/a"), Credentials{})
	if err != nil || len(tags) != maxTagPages || net.count("GET ") != maxTagPages {
		t.Fatalf("tags = %d, %v", len(tags), err)
	}
}

func TestOversizedBodyIsRefused(t *testing.T) {
	client, _ := newFake(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(make([]byte, maxBody+1))
	})
	if _, err := client.Tags(context.Background(), ref(t, "reg.example.com/a"), Credentials{}); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("err = %v", err)
	}
}

func TestHubTagsReadsThreePagesAtMost(t *testing.T) {
	client, net := newFake(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"next":"https://hub.docker.com/v2/repositories/x/y/tags?page=2","results":[{"name":"1.0.0","digest":"` + digestA + `"}]}`))
	})
	tags, err := client.HubTags(context.Background(), ref(t, "x/y"))
	if err != nil || len(tags) != maxHubPages || tags[0].Digest != digestA || net.count("GET hub.docker.com") != maxHubPages {
		t.Fatalf("tags = %v, %v", tags, err)
	}
	if _, err := client.HubTags(context.Background(), ref(t, "ghcr.io/x/y")); err == nil {
		t.Error("the Hub API was asked about another registry")
	}
}

func TestParseChallenge(t *testing.T) {
	scheme, p := parseChallenge(`Bearer realm="https://a/token",scope="repository:x:pull,push",service=reg`)
	if scheme != "bearer" || p["realm"] != "https://a/token" || p["scope"] != "repository:x:pull,push" || p["service"] != "reg" {
		t.Errorf("%s %v", scheme, p)
	}
}
