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
