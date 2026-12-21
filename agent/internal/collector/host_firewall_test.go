//go:build linux

package collector

import (
	"context"
	"errors"
	"testing"
)

const nftSample = `{"nftables":[
 {"metainfo":{"version":"1.0.9"}},
 {"chain":{"family":"inet","table":"filter","name":"input","type":"filter","hook":"input","policy":"drop"}},
 {"chain":{"family":"inet","table":"filter","name":"forward","type":"filter","hook":"forward","policy":"accept"}},
 {"chain":{"family":"bridge","table":"br","name":"input","type":"filter","hook":"input","policy":"accept"}},
 {"rule":{"family":"inet","table":"filter","chain":"input"}},
 {"rule":{"family":"inet","table":"filter","chain":"input"}},
 {"rule":{"family":"inet","table":"filter","chain":"forward"}}
]}`

func TestCollectHostFirewall(t *testing.T) {
	old := runFirewallTool
	t.Cleanup(func() { runFirewallTool = old })
	fake := func(outputs map[string]string) {
		runFirewallTool = func(_ context.Context, name string, _ ...string) ([]byte, error) {
			if out, ok := outputs[name]; ok {
				return []byte(out), nil
			}
			return nil, errors.New("not found")
		}
	}
	cases := []struct {
		name    string
		outputs map[string]string
		want    *HostFirewall
	}{
		{"nftables", map[string]string{"nft": nftSample}, &HostFirewall{"nftables", "drop", 2}},
		{"nft without input chain falls back", map[string]string{"nft": `{"nftables":[]}`, "iptables": "-P INPUT ACCEPT\n"}, &HostFirewall{"iptables", "accept", 0}},
		{"iptables", map[string]string{"iptables": "-P INPUT DROP\n-A INPUT -i lo -j ACCEPT\n-A INPUT -p tcp --dport 22 -j ACCEPT\n"}, &HostFirewall{"iptables", "drop", 2}},
		{"nothing readable", nil, nil},
		{"garbage", map[string]string{"nft": "x", "iptables": "x"}, nil},
	}
	for _, c := range cases {
		fake(c.outputs)
		got := collectHostFirewall(context.Background())
		if (got == nil) != (c.want == nil) || (got != nil && *got != *c.want) {
			t.Errorf("%s: got %+v want %+v", c.name, got, c.want)
		}
	}
}
