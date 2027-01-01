package alerts

import (
	"strings"
	"testing"
	"time"

	"github.com/serversupervisor/server/internal/config"
	"github.com/serversupervisor/server/internal/models"
	"github.com/serversupervisor/server/internal/services/notifychannels"
)

func TestNtfyTopicURL(t *testing.T) {
	tests := []struct {
		name  string
		base  string
		topic string
		want  string
	}{
		{
			name:  "no topic returns base unchanged",
			base:  "https://ntfy.example.lan/default-topic",
			topic: "",
			want:  "https://ntfy.example.lan/default-topic",
		},
		{
			name:  "topic override rebuilds path on self-hosted server",
			base:  "https://ntfy.example.lan/default-topic",
			topic: "critical-alerts",
			want:  "https://ntfy.example.lan/critical-alerts",
		},
		{
			name:  "topic override on self-hosted server with no path configured",
			base:  "https://ntfy.example.lan",
			topic: "critical-alerts",
			want:  "https://ntfy.example.lan/critical-alerts",
		},
		{
			name:  "no base configured falls back to public ntfy.sh",
			base:  "",
			topic: "critical-alerts",
			want:  "https://ntfy.sh/critical-alerts",
		},
		{
			name:  "unparseable base falls back to public ntfy.sh",
			base:  "not a url",
			topic: "critical-alerts",
			want:  "https://ntfy.sh/critical-alerts",
		},
		{
			name:  "no base and no topic yields empty URL (channel gets skipped downstream)",
			base:  "",
			topic: "",
			want:  "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ntfyTopicURL(tt.base, tt.topic); got != tt.want {
				t.Errorf("ntfyTopicURL(%q, %q) = %q, want %q", tt.base, tt.topic, got, tt.want)
			}
		})
	}
}

func TestFormatDuration(t *testing.T) {
	tests := []struct {
		seconds int
		want    string
	}{
		{seconds: 30, want: "30s"},
		{seconds: 90, want: "1 min"},
		{seconds: 300, want: "5 min"},
		{seconds: 3600, want: "1h"},
		{seconds: 7200, want: "2h"},
		{seconds: 86400, want: "1j"},
		{seconds: 90000, want: "1j1h"},
		{seconds: 183600, want: "2j3h"},
	}

	for _, tt := range tests {
		if got := formatDuration(tt.seconds); got != tt.want {
			t.Errorf("formatDuration(%d) = %q, want %q", tt.seconds, got, tt.want)
		}
	}
}

func TestResolvedEvent(t *testing.T) {
	rule := models.AlertRule{ID: 3, Metric: "cpu"}
	host := models.Host{ID: "host-1", Name: "srv-01"}
	inc := models.AlertIncident{
		ID:          42,
		Value:       91.5,
		TriggeredAt: time.Now().Add(-90 * time.Second),
	}

	ev := resolvedEvent(rule, host, inc)

	if len(ev.Channels) != 1 || ev.Channels[0] != "browser" {
		t.Errorf("resolvedEvent Channels = %v, want [browser]", ev.Channels)
	}
	if ev.Push == nil {
		t.Fatal("resolvedEvent Push = nil, want non-nil")
	}
	want := "srv-01 — revenu à la normale (91.50%, durée 1 min)"
	if ev.Push.Body != want {
		t.Errorf("resolvedEvent Push.Body = %q, want %q", ev.Push.Body, want)
	}
	if ev.Push.Status != "resolved" {
		t.Errorf("resolvedEvent Push.Status = %q, want %q", ev.Push.Status, "resolved")
	}
}

func TestFiredEvent_ChatMessage(t *testing.T) {
	warn, crit := 70.0, 90.0
	rule := models.AlertRule{ID: 7, Metric: "cpu", Operator: ">", ThresholdWarn: &warn, ThresholdCrit: &crit,
		Actions: models.AlertActions{Channels: []string{"slack", "teams", "discord"}}}
	host := models.Host{ID: "h1", Name: "web-1"}

	ev := firedEvent(&config.Config{}, rule, host, 95, 12, nil)
	if ev.Chat == nil {
		t.Fatal("firedEvent must carry a chat message")
	}
	if ev.Chat.Title != "ServerSupervisor Alert" || !strings.Contains(ev.Chat.Text, "web-1") {
		t.Errorf("unexpected chat message: %+v", ev.Chat)
	}
	// The notification opens the active view on this very incident.
	if ev.Push.URL != "/alerts?tab=warroom&incident=12" {
		t.Errorf("push URL = %q", ev.Push.URL)
	}
	if link := alertEmailData(&config.Config{BaseURL: "https://ss.example/"}, rule, host, 95, 12).IncidentLink; link != "https://ss.example/alerts?tab=warroom&incident=12" {
		t.Errorf("e-mail link = %q", link)
	}
	if ev.Chat.Color != 0xd63939 {
		t.Errorf("crit color = %#x", ev.Chat.Color)
	}
	if got := firedEvent(&config.Config{}, rule, host, 75, 12, nil).Chat.Color; got != 0xf59f00 {
		t.Errorf("warn color = %#x", got)
	}
}

func TestBuildAlertMessage_PVEFirewall(t *testing.T) {
	host := models.Host{ID: "proxmox:global", Name: "Cluster Proxmox"}
	cases := map[string]string{
		"pve_firewall_findings_open": "Constats pare-feu Proxmox > 3 sur Cluster Proxmox",
		"pve_firewall_max_severity":  "Gravité max pare-feu Proxmox > 3 sur Cluster Proxmox",
	}
	for metric, want := range cases {
		rule := models.AlertRule{SourceType: models.AlertSourceProxmox, Metric: metric, Operator: ">"}
		if got := buildAlertMessage(rule, host, 3); !strings.Contains(got, want) {
			t.Errorf("%s: %q does not contain %q", metric, got, want)
		}
	}
}

func TestPVEFirewallSeverityRank(t *testing.T) {
	for sev, want := range map[string]int{"high": 3, "medium": 2, "low": 1, "": 0, "bogus": 0} {
		if got := pveFirewallSeverityRank(sev); got != want {
			t.Errorf("rank(%q) = %d, want %d", sev, got, want)
		}
	}
}

func TestFiredEventNtfyClickOpensTheIncident(t *testing.T) {
	rule := models.AlertRule{ID: 1, Metric: "cpu", Operator: ">"}
	host := models.Host{ID: "h1", Name: "web-01"}

	ev := firedEvent(&config.Config{BaseURL: "https://ss.example/"}, rule, host, 95, 12, nil)
	if ev.NtfyClick != "https://ss.example/alerts?tab=warroom&incident=12" {
		t.Errorf("NtfyClick = %q", ev.NtfyClick)
	}
	if ev = firedEvent(&config.Config{}, rule, host, 95, 12, nil); ev.NtfyClick != "" {
		t.Errorf("without a base address, NtfyClick = %q", ev.NtfyClick)
	}
}

// A count over every site says which ones, in every channel.
func TestFiredEventNamesTheSites(t *testing.T) {
	host := models.Host{ID: "synthetic:global", Name: "Global"}
	fire := func(metric string, value float64, names ...string) notifychannels.Event {
		rule := models.AlertRule{ID: 1, Metric: metric, Operator: ">"}
		return firedEvent(&config.Config{}, rule, host, value, 12, names)
	}

	down := fire("uptime_down_count", 2, "api.example.com", "example.org")
	want := "Disponibilité, 2 en panne : api.example.com, example.org"
	if down.NtfyBody != want || down.Chat.Text != want || down.Push.Body != want {
		t.Errorf("messages = %q / %q / %q, want %q", down.NtfyBody, down.Chat.Text, down.Push.Body, want)
	}
	if !strings.Contains(down.SMTPBody, "api.example.com, example.org") {
		t.Error("the e-mail does not name the sites")
	}

	if got := fire("ssl_min_days_remaining", 5, "example.org").NtfyBody; got != "Certificat à renouveler, 5 j restants : example.org" {
		t.Errorf("certificate message = %q", got)
	}
	many := fire("uptime_down_count", 12, strings.Split("a b c d e f g h i j k l", " ")...)
	if !strings.HasSuffix(many.NtfyBody, "i, j et 2 de plus") {
		t.Errorf("long list = %q", many.NtfyBody)
	}
}
