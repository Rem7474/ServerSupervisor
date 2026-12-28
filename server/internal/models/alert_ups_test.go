package models

import (
	"errors"
	"testing"

	"github.com/serversupervisor/server/internal/apperr"
)

func TestAlertRuleValidate_UPS(t *testing.T) {
	f := func(v float64) *float64 { return &v }
	ok := func() AlertRule {
		return AlertRule{SourceType: AlertSourceUPS, Metric: MetricUPSOnBattery, Operator: ">=", ThresholdWarn: f(1), ThresholdCrit: f(2)}
	}
	for name, c := range map[string]struct {
		change func(*AlertRule)
		code   string
	}{
		"warning only": {func(*AlertRule) {}, ""},
		"critical":     {func(r *AlertRule) { r.ThresholdCrit = f(1) }, ""},
		"source guess": {func(r *AlertRule) { r.SourceType = "" }, ""},
		"never fires":  {func(r *AlertRule) { r.ThresholdWarn = f(2) }, apperr.CodeAlertUPSThresholdInvalid},
		"percentage":   {func(r *AlertRule) { r.ThresholdWarn, r.ThresholdCrit = f(70), f(85) }, apperr.CodeAlertUPSThresholdInvalid},
		"always fires": {func(r *AlertRule) { r.ThresholdCrit = f(-1) }, apperr.CodeAlertUPSThresholdInvalid},
		"operator":     {func(r *AlertRule) { r.Operator = "<" }, apperr.CodeAlertUPSThresholdInvalid},
		"command":      {func(r *AlertRule) { r.Actions.CommandTrigger = &CommandTrigger{Module: "docker"} }, apperr.CodeAlertUPSNoCommand},
		"other metric": {func(r *AlertRule) { r.Metric = "cpu" }, apperr.CodeAlertUPSMetricRequired},
		"other source": {func(r *AlertRule) { r.SourceType = AlertSourceAgent }, apperr.CodeAlertUPSSourceRequired},
	} {
		t.Run(name, func(t *testing.T) {
			r := ok()
			r.HostID, r.ThresholdClearWarn, r.UPSScope = nil, f(0.5), &UPSMetricScope{UPSID: " "}
			c.change(&r)
			err := r.Validate()
			if c.code == "" {
				if err != nil {
					t.Fatal(err)
				}
				if r.SourceType != AlertSourceUPS || r.ThresholdClearWarn != nil || r.UPSScope != nil || r.TargetType != "" {
					t.Errorf("not normalized: %+v", r)
				}
				return
			}
			var ae *apperr.Error
			if !errors.As(err, &ae) || ae.I18nKey != c.code {
				t.Errorf("error = %v, want %s", err, c.code)
			}
		})
	}
}
