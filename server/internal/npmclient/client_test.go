package npmclient

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestForwardAuth(t *testing.T) {
	root := func(config string) ProxyHost {
		return ProxyHost{Locations: []Location{{Path: "/", AdvancedConfig: config}}}
	}
	cases := []struct {
		name string
		host ProxyHost
		want bool
	}{
		{"auth_request on the host", ProxyHost{AdvancedConfig: "auth_request /outpost.goauthentik.io/auth/nginx;"}, true},
		{"snippet on the root location", root("include /snippets/proxy.conf;\n  include /snippets/authelia-authrequest.conf;"), true},
		{"declaration of the endpoint alone", ProxyHost{AdvancedConfig: "include /snippets/authelia-location.conf;"}, false},
		{"commented out", ProxyHost{AdvancedConfig: "# auth_request /auth;\n# include /snippets/authelia-authrequest.conf;"}, false},
		{"switched off", ProxyHost{AdvancedConfig: "auth_request off;"}, false},
		{"variable taken from a request", ProxyHost{AdvancedConfig: "auth_request_set $user $upstream_http_remote_user;"}, false},
		{"one protected path", ProxyHost{Locations: []Location{{Path: "/admin", AdvancedConfig: "auth_request /auth;"}}}, false},
		{"nothing", ProxyHost{}, false},
	}
	for _, c := range cases {
		if got := c.host.ForwardAuth(); got != c.want {
			t.Errorf("%s: ForwardAuth = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestAccessListLocalOnly(t *testing.T) {
	allow := func(address string) AccessClient { return AccessClient{Address: address, Directive: "allow"} }
	denyAll := AccessClient{Address: "all", Directive: "deny"}
	rules := func(clients ...AccessClient) AccessList { return AccessList{Clients: clients} }
	password := func(satisfyAny bool) AccessList {
		return AccessList{SatisfyAny: satisfyAny, Clients: []AccessClient{allow("192.168.1.0/24")}, Items: []struct{}{{}}}
	}
	anyOf := AccessList{SatisfyAny: true, Clients: []AccessClient{allow("192.168.1.0/24")}}
	cases := []struct {
		name        string
		list        AccessList
		forwardAuth bool
		want        bool
	}{
		{"local ranges and addresses", rules(allow("192.168.0.0/16"), allow("10.1.2.3"), allow("100.64.0.0/10"), allow("fd00::/8"), allow("::1")), false, true},
		{"public address", rules(allow("192.168.0.0/16"), allow("203.0.113.7")), false, false},
		{"everybody", rules(allow("all")), false, false},
		{"every IPv4 address", rules(allow("0.0.0.0/0")), false, false},
		{"range wider than the local one", rules(allow("192.168.0.0/15")), false, false},
		{"public rule after deny all", rules(allow("10.0.0.0/8"), denyAll, allow("203.0.113.7")), false, true},
		{"public rule after a narrower deny", rules(AccessClient{Address: "203.0.113.0/24", Directive: "deny"}, allow("all")), false, false},
		{"no address rule", AccessList{Items: []struct{}{{}}}, false, false},
		{"password and address", password(false), false, true},
		{"password or address", password(true), false, false},
		{"address or external authentication", anyOf, true, false},
		{"satisfy any with nothing else to satisfy", anyOf, false, true},
		{"unreadable address", rules(allow("my-lan")), false, false},
	}
	for _, c := range cases {
		if got := c.list.LocalOnly(c.forwardAuth); got != c.want {
			t.Errorf("%s: LocalOnly = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestGetAccessListsSkipsAnUnreadableOne(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/nginx/access-lists" || r.URL.Query().Get("expand") != "items,clients" || r.Header.Get("Authorization") != "Bearer tok" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write([]byte(`[
			{"id":1,"satisfy_any":true,"items":[{"username":"u","password":""}],"clients":[{"address":"10.0.0.0/8","directive":"allow"}]},
			{"id":"two"},
			{"id":3,"satisfy_any":false,"items":[],"clients":[]}
		]`))
	}))
	defer server.Close()

	lists, err := GetAccessLists(context.Background(), server.URL, "tok")
	if err != nil {
		t.Fatal(err)
	}
	if len(lists) != 2 || lists[0].ID != 1 || lists[1].ID != 3 {
		t.Fatalf("lists = %+v", lists)
	}
	if l := lists[0]; !l.SatisfyAny || len(l.Items) != 1 || len(l.Clients) != 1 || l.Clients[0].Address != "10.0.0.0/8" {
		t.Errorf("first list = %+v", l)
	}
}
