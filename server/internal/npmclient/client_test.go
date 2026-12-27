package npmclient

import "testing"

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
