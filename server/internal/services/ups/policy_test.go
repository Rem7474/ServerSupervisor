package ups

import (
	"strings"
	"testing"

	"github.com/serversupervisor/server/internal/models"
)

// Every command documented by NUT that touches the output, and anything unknown,
// is refused whatever the case or the outlet.
func TestCommandPolicy(t *testing.T) {
	for _, c := range []string{
		"load.off", "load.on", "load.off.delay", "load.on.delay", "shutdown.return", "shutdown.stayoff", "shutdown.stop", "shutdown.reboot",
		"shutdown.reboot.graceful", "shutdown.default", "SHUTDOWN.RETURN", "Load.Off", "outlet.1.load.off", "outlet.1.load.cycle",
		"outlet.2.shutdown.return", "outlet.group.1.load.off", "test.failure.start", "test.failure.stop", "test.panel.start", "test.system.start",
		"calibrate.start", "bypass.start", "bypass.stop", "reset.input.minmax", "reset.watchdog", "driver.killpower", "driver.reload",
		"experimental.ecomode.enable", "test.battery.start.low", "test.battery.start.quick ", "beeper.mute\nINSTCMD rack load.off", "unknown", "",
	} {
		if risk, ok := commandRisk(c, parseFlags("OL")); ok {
			t.Errorf("%q would be sent, risk %s", c, risk)
		}
	}
	for c := range allowedCommands {
		if !strings.HasPrefix(c, "beeper.") && !strings.HasPrefix(c, "test.battery.") {
			t.Errorf("%q is neither a battery test nor the beeper", c)
		}
	}
	for _, c := range []struct{ command, status, risk string }{
		{"beeper.mute", "OB LB", models.UPSRiskLow},
		{"test.battery.stop", "OL RB", models.UPSRiskLow},
		{"test.battery.start.quick", "OL", models.UPSRiskMedium},
		{"test.battery.start.quick", "OL RB", models.UPSRiskHigh},
		{"test.battery.start.deep", "OL", models.UPSRiskHigh},
	} {
		if risk, ok := commandRisk(c.command, parseFlags(c.status)); !ok || risk != c.risk {
			t.Errorf("%s with %s: risk %q", c.command, c.status, risk)
		}
	}
}

func TestVariablePolicy(t *testing.T) {
	for _, n := range []string{
		"outlet.1.switch", "outlet.switch", "OUTLET.1.SWITCH", "outlet.group.2.switch", "ups.timer.shutdown", "ups.timer.reboot", "ups.timer.start",
		"outlet.1.timer.shutdown", "outlet.1.ecocontrol", "ups.shutdown", "driver.flag.allow_killpower", "driver.debug", "Driver.Debug",
	} {
		if !variableBlocked(n) {
			t.Errorf("%s can be changed", n)
		}
	}
	for n, risk := range map[string]string{
		"ups.id": models.UPSRiskLow, "battery.date": models.UPSRiskLow, "ups.delay.shutdown": models.UPSRiskHigh, "battery.charge.low": models.UPSRiskHigh,
		"input.transfer.low": models.UPSRiskHigh, "output.voltage.nominal": models.UPSRiskHigh, "never.heard.of": models.UPSRiskHigh,
	} {
		if variableBlocked(n) || variableRisk(n) != risk {
			t.Errorf("%s: blocked=%t, risk=%s", n, variableBlocked(n), variableRisk(n))
		}
	}
}

func TestCheckValue(t *testing.T) {
	enum := models.UPSWritable{Kind: "enum", Options: []string{"low", "high"}}
	span := models.UPSWritable{Kind: "range", Ranges: []models.UPSRange{{Min: "10", Max: "20"}, {Min: "40", Max: "50"}}}
	number, text := models.UPSWritable{Kind: "number"}, models.UPSWritable{Kind: "text", MaxLength: 4}
	for _, c := range []struct {
		v     models.UPSWritable
		value string
		ok    bool
	}{
		{enum, "low", true}, {enum, "LOW", false}, {enum, "", false},
		{span, "10", true}, {span, "45.5", true}, {span, "30", false}, {span, "1e1", false}, {span, "0x10", false}, {span, "NaN", false}, {span, "", false},
		{number, "-3.5", true}, {number, "inf", false}, {number, "12 V", false},
		{text, "abcd", true}, {text, "", true}, {text, "abcde", false}, {text, "a\nb", false}, {text, `a"b`, false}, {text, `a\b`, false}, {text, "é€", false},
		{models.UPSWritable{Kind: "text"}, strings.Repeat("a", 256), false},
		{models.UPSWritable{Kind: "enum"}, "x", false}, {models.UPSWritable{Kind: "range"}, "1", false},
	} {
		if err := checkValue(c.v, c.value); (err == nil) != c.ok {
			t.Errorf("%s %q: %v", c.v.Kind, c.value, err)
		}
	}
}
