package oauth

import (
	"context"
	"errors"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestClientDocument_NeverReachesAPrivateAddress(t *testing.T) {
	for _, id := range []string{
		"https://127.0.0.1/client", "https://10.0.0.1/client", "https://192.168.1.10/client", "https://169.254.169.254/latest",
		"https://[::1]/client", "https://[fd00::1]/client", "https://[::ffff:10.0.0.1]/client", "https://localhost/client",
	} {
		// The real guard and the real dialer: only the address decides.
		if _, err := newClientStore([]string{id}).get(context.Background(), id); !errors.Is(err, errPrivateAddress) {
			t.Errorf("%s: %v, want the address refused", id, err)
		}
	}
}

func TestPublicAddr(t *testing.T) {
	for addr, want := range map[string]bool{
		"160.79.104.10": true, "2606:4700::1": true,
		"0.0.0.0": false, "100.64.0.1": false, "172.31.0.1": false, "198.18.0.1": false, "224.0.0.1": false, "255.255.255.255": false,
		"::": false, "fe80::1": false, "fc00::1": false, "64:ff9b::a00:1": false, "2002:a00:1::": false, "::ffff:127.0.0.1": false,
	} {
		if got := publicAddr(netip.MustParseAddr(addr)); got != want {
			t.Errorf("publicAddr(%s) = %t, want %t", addr, got, want)
		}
	}
}

func TestClientDocument_FetchRules(t *testing.T) {
	const id = "https://claude.example/client"
	doc := func(fields string) string {
		return `{"client_id":"` + id + `","token_endpoint_auth_method":"none","grant_types":["authorization_code"],` + fields + `}`
	}
	good := doc(`"client_name":"C","redirect_uris":["https://claude.example/cb"]`)
	for name, tc := range map[string]struct {
		status int
		body   string
		ok     bool
	}{
		"valid":                {200, good, true},
		"redirect":             {302, good, false},
		"error page":           {500, good, false},
		"not JSON":             {200, "<html>", false},
		"too large":            {200, doc(`"redirect_uris":["https://claude.example/cb"],"x":"` + strings.Repeat("a", clientMaxBytes) + `"`), false},
		"another client_id":    {200, strings.Replace(good, id, id+"2", 1), false},
		"client with a secret": {200, strings.Replace(good, `"none"`, `"client_secret_basic"`, 1), false},
		"redirect elsewhere":   {200, doc(`"redirect_uris":["https://evil.example/cb"]`), false},
		"plain http redirect":  {200, doc(`"redirect_uris":["http://claude.example/cb"]`), false},
		"other app redirect":   {200, doc(`"redirect_uris":["claude://cb"]`), false},
	} {
		s := newClientStore([]string{id})
		calls := 0
		s.http.Transport = roundTrip(func(*http.Request) (*http.Response, error) {
			calls++
			resp := answer(tc.status, tc.body)
			resp.Header.Set("Location", "https://claude.example/moved")
			return resp, nil
		})
		c, err := s.get(context.Background(), id)
		if (err == nil) != tc.ok {
			t.Errorf("%s: %v, want accepted = %t", name, err, tc.ok)
		}
		if calls != 1 {
			t.Errorf("%s: %d requests, want 1 (a redirect is not followed)", name, calls)
		}
		if tc.ok {
			_, _ = s.get(context.Background(), id)
			s.now = func() time.Time { return time.Now().Add(clientMinCache + time.Second) }
			_, _ = s.get(context.Background(), id)
			if calls != 2 || c.name != "C" {
				t.Errorf("%s: %d requests after two reads and an expiry, want 2", name, calls)
			}
		}
	}
}

func TestClientDocument_UnlistedClientIsNotFetched(t *testing.T) {
	s := newClientStore([]string{"https://claude.example/client"})
	s.http.Transport = roundTrip(func(*http.Request) (*http.Response, error) {
		t.Error("the document of an unlisted client was requested")
		return nil, errors.New("no")
	})
	if _, err := s.get(context.Background(), "https://evil.example/client"); !errors.Is(err, errClientNotAllowed) {
		t.Errorf("got %v", err)
	}
}

func TestCacheTTL(t *testing.T) {
	for header, want := range map[string]time.Duration{
		"":                       clientMinCache,
		"no-store":               clientMinCache,
		"public, max-age=10":     clientMinCache,
		"public, max-age=3600":   time.Hour,
		"max-age=99999999":       clientMaxCache,
		"max-age=99999999999999": clientMaxCache,
	} {
		if got := cacheTTL(header); got != want {
			t.Errorf("cacheTTL(%q) = %s, want %s", header, got, want)
		}
	}
}

func TestClientCacheIsBounded(t *testing.T) {
	s := newClientStore(nil)
	for i := range clientCacheSize + 50 {
		s.store("https://c.example/"+strconv.Itoa(i), cachedClient{expires: time.Now().Add(time.Hour)})
	}
	if len(s.cache) != clientCacheSize {
		t.Errorf("%d clients kept, want %d", len(s.cache), clientCacheSize)
	}
}
