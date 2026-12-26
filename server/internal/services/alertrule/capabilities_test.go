package alertrule

import (
	"context"
	"testing"

	"github.com/serversupervisor/server/internal/models"
)

func TestAgentCapabilitiesOfferEnabledLogDetectionRules(t *testing.T) {
	ctx := context.Background()
	without := newSvc(&fakeRepo{})
	for _, m := range without.AgentCapabilities(ctx) {
		if validAlertMetrics[m.Metric] == false {
			t.Fatalf("catalog advertises %q which validation rejects", m.Metric)
		}
	}

	svc := NewService(&fakeRepo{}, func(models.AlertRule) {}, EngineFuncs{
		LogDetectionRules: func(context.Context) []models.LogDetectionRule {
			return []models.LogDetectionRule{{Key: "ssh_root_login", Name: "SSH root"}}
		},
	})
	var found *models.AlertMetricCapability
	for _, m := range svc.AgentCapabilities(ctx) {
		if m.Metric == "log_detection:ssh_root_login" {
			found = &m
		}
		if err := validateAlertRuleMetricOperator(m.Metric, ">"); err != nil {
			t.Errorf("%s offered but invalid: %v", m.Metric, err)
		}
	}
	silence := false
	for _, m := range svc.AgentCapabilities(ctx) {
		silence = silence || m.Metric == "log_silence_seconds"
	}
	if !silence {
		t.Fatal("the silent-host metric must be offered when logs are enabled")
	}
	if found == nil || !found.SupportsThreshold || !found.SupportsHostFilter {
		t.Fatalf("detection metric missing or mis-flagged: %+v", found)
	}
	// Host-level catalogs keep detection metrics, which need no collector.
	kept := filterMetricsByCollectors(svc.AgentCapabilities(ctx), map[string]bool{})
	ok := false
	for _, m := range kept {
		ok = ok || m.Metric == "log_detection:ssh_root_login"
	}
	if !ok {
		t.Fatal("detection metric dropped from the per-host catalog")
	}
}

func TestProxmoxCapabilitiesOfferFirewallMetrics(t *testing.T) {
	resp, err := newSvc(&fakeRepo{}).ProxmoxCapabilities(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, m := range resp.ProxmoxMetrics {
		seen[m.Metric] = true
		if err := validateAlertRuleMetricOperator(m.Metric, ">"); err != nil {
			t.Errorf("%s offered but invalid: %v", m.Metric, err)
		}
		if m.SupportsHostFilter {
			t.Errorf("%s is not host-scoped", m.Metric)
		}
	}
	for _, want := range []string{"pve_firewall_findings_open", "pve_firewall_max_severity"} {
		if !seen[want] {
			t.Errorf("%s missing from the Proxmox catalog", want)
		}
	}
}
